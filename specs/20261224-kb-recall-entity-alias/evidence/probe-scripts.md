# 探测脚本

在 deploy-lightrag-1 容器内以 python3 只读运行，API Key 读取容器环境变量，不写入任何数据。

## 完整召回预算对照（复现 client.go + service.go + golden/cases.go）

```python
import json,os,re,urllib.request
G=re.compile(r'^xlh-g-([a-z0-9][a-z0-9_-]{0,63})-[0-9a-f]{64}\.txt$')
M=re.compile(r'^(xlh-[0-9a-f]{64}\.txt|xlh-g-[a-z0-9][a-z0-9_-]{0,63}-[0-9a-f]{64}\.txt|xlh-legacy-[1-9][0-9]*\.txt)$')
cases=[
("01","黑神话悟空 劈棍 立棍 戳棍 法术 战斗机制","mix","black-myth-wukong",5,1,["悟空"],["劈棍","立棍","戳棍","法术"],["只狼","最低配置","Windows 10"]),
("02","艾尔登法环 玛莲妮亚 骨灰召唤 职业构筑","hybrid","elden-ring",5,1,["艾尔登法环"],["玛莲妮亚","骨灰"],["博德之门","最低配置","Keycap"]),
("03","博德之门3 职业 子职业 兼职 回合制战斗","local","baldurs-gate-3",5,1,["博德之门"],["职业","兼职","回合制"],["巫师3","最低配置"]),
("04","赛博朋克2077 夜之城 义体改造 黑客流派 势力","global","cyberpunk-2077",5,1,["赛博朋克"],["夜之城","义体"],["PUBG","艾尔登法环","最低配置"]),
("05","空洞骑士 护符 护符槽 过载 骨钉 灵魂法术","local","hollow-knight",5,1,["空洞骑士"],["护符","骨钉","灵魂"],["赛博朋克","最低配置"]),
("06","哈迪斯 众神祝福 双重祝福 冥府武器 黑夜圣镜","hybrid","hades",5,1,["哈迪斯"],["祝福","冥府武器"],["Art Exhibition","最低配置"]),
("07","杀戮尖塔 铁甲战士 静默猎手 遗物 进阶模式","mix","slay-the-spire",5,1,["杀戮尖塔"],["遗物","进阶"],["Neowsletter","最低配置"]),
("08","Apex 英雄 传奇职业 进化护甲 排位赛 积分规则","global","apex-legends",5,1,["Apex"],["护甲","排位"],["PUBG","最低配置"]),
("09","黑神话悟空 定身术 聚形散气 法宝 绣花针 芭蕉扇 Boss克制","hybrid","black-myth-wukong",6,2,["法宝"],["定身术","法宝"],["只狼","艾尔登法环","Winter Sale"]),
("10","玛莲妮亚 水鸟乱舞 二阶段 猩红腐败 弱点 克制 打法","mix","elden-ring",6,2,["玛莲妮亚"],["玛莲妮亚","水鸟乱舞","猩红腐败"],["黑神话","博德之门","Keycap"]),
("11","博德之门3 荣誉模式 传奇动作 策略模式 兼职 动作 附赠动作","hybrid","baldurs-gate-3",6,2,["荣誉模式"],["荣誉模式","传奇动作","兼职"],["巫师3","赛博朋克","最低配置"]),
("12","赛博朋克2077 黑客流派 快速破解 网络接入仓 斯安威斯坦 义体槽位","mix","cyberpunk-2077",6,2,["义体"],["黑客","快速破解","义体"],["PUBG","艾尔登法环","Windows 10"]),
]
def managed_src(fp):
    fp=(fp or "").strip()
    if M.match(fp): return fp
    if "<SEP>" not in fp: return ""
    out=[]; seen=set()
    for p in fp.split("<SEP>"):
        p=p.strip()
        if M.match(p) and p not in seen: seen.add(p); out.append(p)
    return "<SEP>".join(out)
def conflicts(sk, want):
    for p in sk.split("<SEP>"):
        m=G.match(p.strip())
        if m and m.group(1)!=want: return True
    return False
def extract_game(sk):
    found=""
    for p in sk.split("<SEP>"):
        m=G.match(p.strip())
        if not m: continue
        if not found: found=m.group(1)
        elif found!=m.group(1): return ""
    return found
def env_game(text):
    for line in text.splitlines()[:12]:
        s=line.strip()
        if s.lower().startswith("game-code:"): return s[len("game-code:"):].strip().lower()
    return ""
def normalize_ev(d):
    refs={str(r.get("reference_id","")).strip(): managed_src(r.get("file_path","")) for r in d.get("references",[]) if str(r.get("reference_id","")).strip() and managed_src(r.get("file_path",""))}
    seen=set(); C,R,E=[],[],[]
    def add(dst,kind,text,raw,attrs):
        ref=str(raw.get("reference_id","")).strip()
        src=managed_src(raw.get("file_path","")) or refs.get(ref,"")
        text=(text or "").strip()
        if not src or not text: return
        if len(text)>2000: text=text[:1999]+"…"
        k=kind+"\0"+src+"\0"+text
        if k in seen: return
        seen.add(k); dst.append((kind,src,text,attrs))
    for x in d["chunks"]: add(C,"chunk",x.get("content",""),x,{})
    for x in d["entities"]: add(E,"entity",x.get("description",""),x,{"name":x.get("entity_name","").strip()})
    for x in d["relationships"]: add(R,"relationship",x.get("description",""),x,{"source":x.get("src_id","").strip(),"target":x.get("tgt_id","").strip()})
    sel=[]
    def take(b,n):
        t=b[:n]; del b[:n]; sel.extend(t)
    take(C,16); take(R,8); take(E,8)
    for b in (C,R,E):
        if len(sel)>=32: break
        take(b, 32-len(sel))
    return sel
def filter_game(items, want, lim):
    ms,cs=set(),set(); codes=[]; conf=[]
    for kind,sk,text,attrs in items:
        skl=sk.lower()
        if conflicts(sk,want): conf.append(True); codes.append(""); cs.add(skl); continue
        conf.append(False)
        c=extract_game(sk) or env_game(text)
        codes.append(c)
        if c and skl:
            (ms if c==want else cs).add(skl)
    matched,neutral=[],[]
    for i,it in enumerate(items):
        if conf[i]: continue
        c=codes[i]; skl=it[1].lower()
        if c and c!=want: continue
        if not c and skl and skl in cs and skl not in ms: continue
        (matched if (c==want or (skl and skl in ms)) else neutral).append(it)
    return (matched+neutral)[:lim]
def eval_case(c,et,rt,tot):
    cid,q,mode,gc,lim,minh,kws,ents,forb=c
    body={"query":q+"\nGame-Code: "+gc,"mode":mode,"top_k":20,"chunk_top_k":12,"max_total_tokens":tot,"include_references":True}
    if et is not None: body["max_entity_tokens"]=et; body["max_relation_tokens"]=rt
    req=urllib.request.Request("http://localhost:9621/query/data",data=json.dumps(body).encode(),headers={"Content-Type":"application/json","X-API-Key":os.environ["LIGHTRAG_API_KEY"]})
    d=json.load(urllib.request.urlopen(req,timeout=90))["data"]
    raw_c=len(d["chunks"])
    sel=filter_game(normalize_ev(d), gc, lim)
    parts=[]; leak=0
    for kind,sk,text,attrs in sel:
        pre=""
        if attrs.get("name"): pre=attrs["name"]+": "
        elif attrs.get("source"): pre=attrs["source"]+((" -> "+attrs["target"]) if attrs.get("target") else "")+": "
        parts.append(pre+text)
        if conflicts(sk,gc) or (env_game(text) and env_game(text)!=gc): leak+=1
    comb="\n".join(parts).lower()
    kwc=sum(k.lower() in comb for k in kws)/len(kws)
    erc=sum(e.lower() in comb for e in ents)/len(ents)
    fhc=sum(f.lower() in comb for f in forb)
    ok=len(sel)>=minh and kwc>=1.0 and erc>=0.8 and leak==0 and fhc==0
    kinds="".join(x[0][0] for x in sel)
    return ok,raw_c,round(kwc,2),round(erc,2),fhc,leak,kinds
configs=[("base(N/N/12k)",None,None,12000),("3k/3k/12k",3000,3000,12000),("4k/4k/20k",4000,4000,20000),("6k/8k/30k",6000,8000,30000)]
for label,et,rt,tot in configs:
    print("===", label)
    passed=0
    for c in cases:
        res=eval_case(c,et,rt,tot)
        if res[0]: passed+=1
        print(f"  {c[0]} {c[2]:6s} pass={int(res[0])} rawC={res[1]:2d} kw={res[2]:.2f} ent={res[3]:.2f} forb={res[4]} leak={res[5]} kinds={res[6]}")
    print(f"  TOTAL PASS {passed}/12")
```

## 全量 1,750 标签与收紧词边界规则扫描（104 兼容 / 17 待复核）

```python
import json,os,re,urllib.request,urllib.parse,collections
H={"X-API-Key":os.environ["LIGHTRAG_API_KEY"]}
g=lambda p: json.load(urllib.request.urlopen(urllib.request.Request("http://localhost:9621"+p,headers=H),timeout=60))
L=g("/graph/label/list")
print("TOTAL_LABELS", len(L))
print("BRAND_SUBSTR", [n for n in L if "小蓝盒" in n or "xiaolanhe" in n.lower()])
P=re.compile(r'^(.*?)\s*' + r'[（(]' + r'([^（）()]*)' + r'[)）]\s*$')
G=re.compile(r'^xlh-g-([a-z0-9][a-z0-9_-]{0,63})-[0-9a-f]{64}\.txt$')
def split(n):
    m=P.match(n); return (m.group(1).strip(), m.group(2).strip()) if m and m.group(1).strip() else (n.strip(),"")
by_exact=collections.defaultdict(list)
by_compact=collections.defaultdict(list)
for n in L:
    b=split(n)[0]
    by_exact[b].append(n)
    by_compact[re.sub(r'[\s·・:：\-_]+','',b).lower()].append(n)
print("COMPACT_BASE_DIFF_COUNT", sum(1 for ns in by_compact.values() if len({split(x)[0] for x in ns})>1))
cand=[n for ns in by_exact.values() if len(ns)>1 or any("小蓝盒" in x or "xiaolanhe" in x.lower() for x in ns) for n in ns]
info={}
for n in set(cand):
    d=g("/graphs?"+urllib.parse.urlencode({"label":n,"max_depth":1,"max_nodes":1}))
    p=next(x for x in d["nodes"] if x["properties"].get("entity_id")==n)["properties"]
    gs={m.group(1) for fp in p.get("file_path","").split("<SEP>") if (m:=G.match(fp.strip()))}
    info[n]=(gs, p.get("entity_type",""), p.get("description","").replace("\n"," ").replace("<SEP>"," / "))
groups=collections.defaultdict(list); skipped=[]
for n,(gs,et,desc) in info.items():
    if len(gs)!=1: skipped.append((n,sorted(gs))); continue
    groups[(next(iter(gs)), split(n)[0])].append(n)
def norm_alias(a):
    t=a.strip().endswith("...") or a.strip().endswith("…")
    s=a.lower().replace("…","").replace("...","").strip(" .")
    if len(s)>=4 and s.endswith("s") and not s.endswith(("ss","us","is")):
        s=s[:-1]
    return s, t
def pair_compat(a1,a2):
    s1,t1=norm_alias(a1); s2,t2=norm_alias(a2)
    if s1==s2: return True
    (short,ts),(long,_)=((s1,t1),(s2,t2)) if len(s1)<=len(s2) else ((s2,t2),(s1,t1))
    if not long.startswith(short): return False
    if ts: return True
    return long[len(short)] in " ,:-"
def compat(v):
    als=[split(n)[1] for n in v if split(n)[1]]
    return all(pair_compat(als[i],als[j]) for i in range(len(als)) for j in range(i+1,len(als)))
merge={k:sorted(v) for k,v in groups.items() if len(v)>1}
ok={k:v for k,v in merge.items() if compat(v)}
bad={k:v for k,v in merge.items() if not compat(v)}
single=sum(1 for v in ok.values() if len([n for n in v if split(n)[1]])==1 and any(split(n)[1]=="" for n in v))
multi=len(ok)-single
print(f"MERGE_GROUPS={len(merge)} ENTITIES={sum(len(v) for v in merge.values())} OK={len(ok)} (single={single} multi={multi}) OK_ENT={sum(len(v) for v in ok.values())} REVIEW={len(bad)} REVIEW_ENT={sum(len(v) for v in bad.values())} SKIPPED={len(skipped)}")
for n in ["电击(Zap)","电击(Zap/Zap+)"]:
    if n in info: print("ZAP:", n, "|", info[n][1], "|", info[n][2][:200])
print("REVIEW_GROUPS:")
for k,v in sorted(bad.items()): print(" ", k[0], v)
```
