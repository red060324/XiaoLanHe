import { CommunityAdmin } from './ChannelPicker';
import { FormEvent, useEffect, useRef, useState } from 'react';
import {
  AccountSession, AssistantProfile, KnowledgeDocument, KnowledgeDocumentDraft, KnowledgeDocumentPage, User,
  changeAccountPassword, clearAssistantProfile, clearInferredPreferences, createKnowledgeDocument, deleteKnowledgeDocument,
  getAssistantProfile, getKnowledgeTrack, listAccountSessions, listKnowledgeDocuments, replaceAssistantProfile,
  revokeAccountSession, revokeOtherAccountSessions, updateAccountProfile
} from '../lib/api';
import FlashSaleAdmin from './FlashSaleAdmin';

type Props = {
  user: User;
  authBusy: boolean;
  onSignOut: () => void;
  onUserUpdated?: (user: User) => void;
};

const emptyProfile: AssistantProfile = { favoriteGenres: [], preferredPlatforms: [], defaultRegion: '', preferredLanguages: [], autoMemoryEnabled: false };
const emptyDocument: KnowledgeDocumentDraft = { sourceType: 'guide', title: '', sourceUrl: '', gameCode: '', regionCode: '', patchVersion: '', contentText: '' };
const terminalKnowledgeStatuses = new Set(['PROCESSED', 'FAILED']);
const emptyKnowledgePage: KnowledgeDocumentPage = { items: [], page: 1, pageSize: 20, totalCount: 0, totalPages: 0 };

function values(text: string): string[] {
  return text.split(',').map((value) => value.trim()).filter(Boolean);
}

function message(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback;
}

function hasStatus(error: unknown, status: number): boolean {
  return typeof error === 'object' && error !== null && 'status' in error && (error as { status?: unknown }).status === status;
}

function waitForPoll(signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const timer = window.setTimeout(resolve, 1000);
    signal.addEventListener('abort', () => {
      window.clearTimeout(timer);
      reject(new DOMException('Aborted', 'AbortError'));
    }, { once: true });
  });
}

export default function AccountSettings({ user, authBusy, onSignOut, onUserUpdated }: Props) {
  const [accountDisplayName, setAccountDisplayName] = useState(user.displayName);
  const [accountBio, setAccountBio] = useState(user.bio ?? '');
  const [accountBusy, setAccountBusy] = useState(false);
  const [accountNotice, setAccountNotice] = useState('');
  const [accountError, setAccountError] = useState('');

  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [pwBusy, setPwBusy] = useState(false);
  const [pwNotice, setPwNotice] = useState('');
  const [pwError, setPwError] = useState('');

  const [sessions, setSessions] = useState<AccountSession[]>([]);
  const [sessionsBusy, setSessionsBusy] = useState(false);
  const [sessionsNotice, setSessionsNotice] = useState('');

  const [profile, setProfile] = useState<AssistantProfile>(emptyProfile);
  const [profileBusy, setProfileBusy] = useState(false);
  const [profileNotice, setProfileNotice] = useState('');
  const [profileError, setProfileError] = useState('');
  const [draft, setDraft] = useState<KnowledgeDocumentDraft>(emptyDocument);
  const [documents, setDocuments] = useState<KnowledgeDocument[]>([]);
  const [documentPage, setDocumentPage] = useState<KnowledgeDocumentPage>(emptyKnowledgePage);
  const [knowledgeAvailable, setKnowledgeAvailable] = useState<boolean | null>(null);
  const [knowledgeBusy, setKnowledgeBusy] = useState(false);
  const [knowledgeNotice, setKnowledgeNotice] = useState('');
  const [knowledgeError, setKnowledgeError] = useState('');
  const generation = useRef(0);
  const pollController = useRef<AbortController | null>(null);

  useEffect(() => {
    setAccountDisplayName(user.displayName);
    setAccountBio(user.bio ?? '');
  }, [user.id, user.displayName, user.bio]);

  useEffect(() => {
    const current = ++generation.current;
    setProfileBusy(true);
    setProfileError('');
    void getAssistantProfile().then((value) => {
      if (generation.current === current) setProfile(value);
    }).catch((error) => {
      if (generation.current === current) setProfileError(message(error, '助手偏好加载失败'));
    }).finally(() => {
      if (generation.current === current) setProfileBusy(false);
    });
    if (typeof listAccountSessions === 'function') {
      void listAccountSessions().then((list) => {
        if (generation.current === current) setSessions(list);
      }).catch(() => {});
    }
    if (user.role === 'admin') void refreshDocuments(1, current);
    return () => {
      generation.current++;
      pollController.current?.abort();
    };
  }, [user.id, user.role]);

  async function submitAccountProfile(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setAccountBusy(true);
    setAccountError('');
    setAccountNotice('');
    try {
      const updated = await updateAccountProfile({ displayName: accountDisplayName.trim(), bio: accountBio.trim() });
      onUserUpdated?.(updated);
      setAccountNotice('个人资料已保存。');
    } catch (error) {
      setAccountError(message(error, '个人资料保存失败'));
    } finally {
      setAccountBusy(false);
    }
  }

  async function submitChangePassword(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPwError('');
    setPwNotice('');
    if (newPassword.length < 8 || newPassword.length > 64) {
      setPwError('新密码长度需在 8-64 位之间。');
      return;
    }
    if (newPassword !== confirmPassword) {
      setPwError('两次输入的新密码不一致。');
      return;
    }
    setPwBusy(true);
    try {
      await changeAccountPassword({ currentPassword, newPassword });
      setCurrentPassword('');
      setNewPassword('');
      setConfirmPassword('');
      setPwNotice('密码已修改，其他登录设备已自动下线。');
      if (typeof listAccountSessions === 'function') {
        const list = await listAccountSessions();
        setSessions(list);
      }
    } catch (error) {
      setPwError(message(error, '密码修改失败，请检查当前密码'));
    } finally {
      setPwBusy(false);
    }
  }

  async function handleRevokeSession(id: string) {
    setSessionsBusy(true);
    setSessionsNotice('');
    try {
      await revokeAccountSession(id);
      setSessions((prev) => prev.filter((item) => item.id !== id));
      setSessionsNotice('已下线该设备。');
    } finally {
      setSessionsBusy(false);
    }
  }

  async function handleRevokeOtherSessions() {
    setSessionsBusy(true);
    setSessionsNotice('');
    try {
      await revokeOtherAccountSessions();
      setSessions((prev) => prev.filter((item) => item.isCurrent));
      setSessionsNotice('已退出所有其他设备。');
    } finally {
      setSessionsBusy(false);
    }
  }

  async function refreshDocuments(pageNumber = documentPage.page, current = generation.current) {
    setKnowledgeBusy(true);
    setKnowledgeError('');
    try {
      let page = await listKnowledgeDocuments(pageNumber);
      if (pageNumber > 1 && page.items.length === 0 && page.totalPages < pageNumber) {
        page = await listKnowledgeDocuments(Math.max(1, page.totalPages));
      }
      if (generation.current === current) {
        setDocuments(page.items);
        setDocumentPage(page);
        setKnowledgeAvailable(true);
      }
    } catch (error) {
      if (generation.current === current) {
        if (hasStatus(error, 404)) {
          setDocuments([]);
          setDocumentPage(emptyKnowledgePage);
          setKnowledgeAvailable(false);
          setKnowledgeError('');
        } else {
          setKnowledgeAvailable(null);
          setKnowledgeError(message(error, '知识文档加载失败'));
        }
      }
    } finally {
      if (generation.current === current) setKnowledgeBusy(false);
    }
  }

  async function saveProfile(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setProfileBusy(true);
    setProfileError('');
    setProfileNotice('');
    try {
      const saved = await replaceAssistantProfile(profile);
      setProfile(saved);
      setProfileNotice('助手偏好已保存。');
    } catch (error) {
      setProfileError(message(error, '助手偏好保存失败'));
    } finally {
      setProfileBusy(false);
    }
  }

  async function clearProfile() {
    setProfileBusy(true);
    setProfileError('');
    setProfileNotice('');
    try {
      await clearAssistantProfile();
      setProfile(emptyProfile);
      setProfileNotice('助手偏好已清空。');
    } catch (error) {
      setProfileError(message(error, '助手偏好清空失败'));
    } finally {
      setProfileBusy(false);
    }
  }

  async function clearInferred() {
    setProfileBusy(true);
    setProfileError('');
    setProfileNotice('');
    try {
      await clearInferredPreferences();
      setProfile((current) => ({ ...current, inferredPreferences: undefined }));
      setProfileNotice('自动记忆已清空。');
    } catch (error) {
      setProfileError(message(error, '自动记忆清空失败'));
    } finally {
      setProfileBusy(false);
    }
  }

  async function pollTrack(trackId: string, requestGeneration: number) {
    const controller = new AbortController();
    pollController.current?.abort();
    pollController.current = controller;
    for (let attempt = 0; attempt < 60; attempt++) {
      if (attempt > 0) await waitForPoll(controller.signal);
      const track = await getKnowledgeTrack(trackId, controller.signal);
      if (generation.current !== requestGeneration || controller.signal.aborted) return;
      const statuses = track.documents.map((document) => document.status.toUpperCase());
      if (statuses.some((status) => status === 'FAILED')) throw new Error('LightRAG 索引失败');
      if (statuses.length > 0 && statuses.every((status) => terminalKnowledgeStatuses.has(status))) {
        setKnowledgeNotice('知识文档索引完成。');
        await refreshDocuments(1, requestGeneration);
        return;
      }
    }
    setKnowledgeNotice('索引仍在进行，可稍后刷新文档列表。');
  }

  async function submitKnowledge(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const current = generation.current;
    setKnowledgeBusy(true);
    setKnowledgeError('');
    setKnowledgeNotice('');
    try {
      const accepted = await createKnowledgeDocument(draft);
      if (generation.current !== current) return;
      setKnowledgeNotice(accepted.replayed ? '已找到同一文档，继续跟踪索引。' : '文档已接收，正在建立索引。');
      setDraft(emptyDocument);
      await pollTrack(accepted.trackId, current);
    } catch (error) {
      if (generation.current === current && !(error instanceof DOMException && error.name === 'AbortError')) setKnowledgeError(message(error, '知识文档提交失败'));
    } finally {
      if (generation.current === current) setKnowledgeBusy(false);
    }
  }

  async function removeDocument(documentId: string) {
    if (!window.confirm('确认删除这份知识文档？删除完成前可能仍可被检索。')) return;
    setKnowledgeBusy(true);
    setKnowledgeError('');
    try {
      await deleteKnowledgeDocument(documentId);
      setKnowledgeNotice('删除已提交，请稍后刷新确认。');
      await refreshDocuments(documentPage.page);
    } catch (error) {
      setKnowledgeError(message(error, '知识文档删除失败'));
    } finally {
      setKnowledgeBusy(false);
    }
  }

  return (
    <section className="settings-stack">
      <article className="settings-card account-summary"><div><h1>{user.displayName}</h1><p>@{user.username} · {user.role}</p>{user.bio ? <p className="xlh-account-bio">{user.bio}</p> : null}</div><button type="button" disabled={authBusy} onClick={onSignOut}>退出登录</button></article>
      <form className="settings-card settings-form" onSubmit={submitAccountProfile} aria-busy={accountBusy}>
        <div><h2>个人资料</h2><p>修改你在社区与助手中展示的昵称和个人简介。</p></div>
        <label>显示名称<input aria-label="个人显示名称" maxLength={32} value={accountDisplayName} onChange={(event) => setAccountDisplayName(event.target.value)} required /></label>
        <label>个人简介<textarea aria-label="个人简介" maxLength={280} rows={3} value={accountBio} onChange={(event) => setAccountBio(event.target.value)} placeholder="介绍一下你常玩的游戏类型或平台…" /></label>
        <div className="settings-actions"><button type="submit" disabled={accountBusy || !accountDisplayName.trim()}>保存资料</button></div>
        {accountNotice ? <p className="success-banner" role="status">{accountNotice}</p> : null}
        {accountError ? <p className="error-banner" role="alert">{accountError}</p> : null}
      </form>
      <form className="settings-card settings-form" onSubmit={submitChangePassword} aria-busy={pwBusy}>
        <div><h2>修改密码</h2><p>密码长度需为 8-64 位；修改成功后将自动下线其他登录设备。</p></div>
        <label>当前密码<input aria-label="当前密码" type="password" autoComplete="current-password" value={currentPassword} onChange={(event) => setCurrentPassword(event.target.value)} required /></label>
        <label>新密码<input aria-label="新密码" type="password" autoComplete="new-password" minLength={8} maxLength={64} value={newPassword} onChange={(event) => setNewPassword(event.target.value)} required /></label>
        <label>确认新密码<input aria-label="确认新密码" type="password" autoComplete="new-password" minLength={8} maxLength={64} value={confirmPassword} onChange={(event) => setConfirmPassword(event.target.value)} required /></label>
        <div className="settings-actions"><button type="submit" disabled={pwBusy}>更新密码</button></div>
        {pwNotice ? <p className="success-banner" role="status">{pwNotice}</p> : null}
        {pwError ? <p className="error-banner" role="alert">{pwError}</p> : null}
      </form>
      {sessions.length > 0 ? (
        <section className="settings-card" aria-label="登录设备与会话">
          <div className="xlh-sessions-head">
            <div><h2>登录设备与会话</h2><p>共 {sessions.length} 台活跃设备。</p></div>
            {sessions.some((s) => !s.isCurrent) ? (
              <button type="button" className="outline-button" disabled={sessionsBusy} onClick={() => void handleRevokeOtherSessions()}>
                退出所有其他设备
              </button>
            ) : null}
          </div>
          {sessionsNotice ? <p className="success-banner" role="status">{sessionsNotice}</p> : null}
          <div className="xlh-session-list">
            {sessions.map((item) => (
              <div className="xlh-session-row" key={item.id}>
                <div>
                  <strong>{item.isCurrent ? '当前设备' : '其他设备'} · {item.clientIp || '未知 IP'}</strong>
                  <p>{item.userAgent || '浏览器会话'}</p>
                </div>
                {!item.isCurrent ? (
                  <button type="button" className="outline-button" disabled={sessionsBusy} onClick={() => void handleRevokeSession(item.id)}>
                    下线
                  </button>
                ) : (
                  <span className="xlh-session-current-tag">使用中</span>
                )}
              </div>
            ))}
          </div>
        </section>
      ) : null}
      <form className="settings-card settings-form" onSubmit={saveProfile} aria-busy={profileBusy}>
        <div><h2>助手偏好</h2><p>优先使用你主动填写的偏好；自动记忆默认关闭，关闭后暂停提炼与注入并冻结保留历史记录。</p></div>
        <label>喜欢的类型<input aria-label="喜欢的类型" value={profile.favoriteGenres.join(', ')} onChange={(event) => setProfile({ ...profile, favoriteGenres: values(event.target.value) })} placeholder="rpg, strategy" /></label>
        <label>常用平台<input aria-label="常用平台" value={profile.preferredPlatforms.join(', ')} onChange={(event) => setProfile({ ...profile, preferredPlatforms: values(event.target.value) })} placeholder="pc, ps5" /></label>
        <label>首选语言<input aria-label="首选语言" value={profile.preferredLanguages.join(', ')} onChange={(event) => setProfile({ ...profile, preferredLanguages: values(event.target.value) })} placeholder="zh-CN, en-US" /></label>
        <div className="settings-grid"><label>默认地区<input aria-label="默认地区" value={profile.defaultRegion} onChange={(event) => setProfile({ ...profile, defaultRegion: event.target.value.toUpperCase() })} placeholder="CN" /></label><label>货币<input aria-label="货币" value={profile.currency ?? ''} onChange={(event) => setProfile({ ...profile, currency: event.target.value.toUpperCase() || undefined })} placeholder="CNY" /></label><label>最高价格（分）<input aria-label="最高价格（分）" type="number" min="1" value={profile.maxPriceMinor ?? ''} onChange={(event) => setProfile({ ...profile, maxPriceMinor: event.target.value ? Number(event.target.value) : undefined })} /></label></div>
        <label className="settings-checkbox"><input type="checkbox" aria-label="允许从历史对话自动学习偏好" checked={Boolean(profile.autoMemoryEnabled)} onChange={(event) => setProfile({ ...profile, autoMemoryEnabled: event.target.checked })} />允许从历史对话自动学习偏好（默认关闭）</label>
        {profile.inferredPreferences && (profile.inferredPreferences.favoriteGenres.length > 0 || profile.inferredPreferences.preferredPlatforms.length > 0 || profile.inferredPreferences.dislikedTags.length > 0) ? (
          <div className="settings-inferred" role="region" aria-label="自动记忆记录">
            <p>{profile.autoMemoryEnabled ? '自动记忆已开启，以下偏好会在未设置显式条件时作为补充：' : '自动记忆已暂停（已冻结保留历史记录，当前不会注入对话）：'}</p>
            <p>
              {profile.inferredPreferences.favoriteGenres.length > 0 ? `类型：${profile.inferredPreferences.favoriteGenres.join('、')} ` : ''}
              {profile.inferredPreferences.preferredPlatforms.length > 0 ? `平台：${profile.inferredPreferences.preferredPlatforms.join('、')} ` : ''}
              {profile.inferredPreferences.dislikedTags.length > 0 ? `排斥：${profile.inferredPreferences.dislikedTags.join('、')}` : ''}
            </p>
          </div>
        ) : null}
        <div className="settings-actions"><button type="submit" disabled={profileBusy}>保存偏好</button><button className="outline-button" type="button" disabled={profileBusy} onClick={() => void clearInferred()}>清空自动记忆</button><button className="outline-button" type="button" disabled={profileBusy} onClick={() => void clearProfile()}>清空偏好</button></div>
        {profileNotice ? <p className="success-banner" role="status">{profileNotice}</p> : null}{profileError ? <p className="error-banner" role="alert">{profileError}</p> : null}
      </form>
      {user.role === 'admin' && <CommunityAdmin key={user.id}/>}
      {user.role === 'admin' ? <FlashSaleAdmin ownerId={user.id} /> : null}
      {user.role === 'admin' ? <section className="settings-card knowledge-admin"><div><h2>LightRAG 知识管理</h2><p>文档由官方 LightRAG 异步索引；这里只显示小蓝盒管理的 source。</p></div>{knowledgeAvailable === false ? <p className="knowledge-disabled" role="status">当前部署未启用高级 AI / LightRAG，知识管理功能不可用。</p> : knowledgeAvailable === null && knowledgeBusy ? <p role="status">正在检查 LightRAG 功能…</p> : <><form className="settings-form" onSubmit={submitKnowledge}><label>标题<input aria-label="知识标题" required maxLength={512} value={draft.title} onChange={(event) => setDraft({ ...draft, title: event.target.value })} /></label><div className="settings-grid"><label>来源类型<input aria-label="来源类型" required maxLength={32} value={draft.sourceType} onChange={(event) => setDraft({ ...draft, sourceType: event.target.value })} /></label><label>游戏标识<input aria-label="游戏标识" maxLength={64} value={draft.gameCode} onChange={(event) => setDraft({ ...draft, gameCode: event.target.value })} /></label><label>地区<input aria-label="知识地区" maxLength={32} value={draft.regionCode} onChange={(event) => setDraft({ ...draft, regionCode: event.target.value.toUpperCase() })} /></label><label>版本<input aria-label="补丁版本" maxLength={64} value={draft.patchVersion} onChange={(event) => setDraft({ ...draft, patchVersion: event.target.value })} /></label></div><label>来源 URL<input aria-label="来源 URL" type="url" maxLength={2048} value={draft.sourceUrl} onChange={(event) => setDraft({ ...draft, sourceUrl: event.target.value })} /></label><label>正文<textarea aria-label="知识正文" required maxLength={1048576} rows={8} value={draft.contentText} onChange={(event) => setDraft({ ...draft, contentText: event.target.value })} /></label><div className="settings-actions"><button type="submit" disabled={knowledgeBusy}>提交并跟踪索引</button><button className="outline-button" type="button" disabled={knowledgeBusy} onClick={() => void refreshDocuments(documentPage.page)}>刷新列表</button></div></form>{knowledgeNotice ? <p className="success-banner" role="status">{knowledgeNotice}</p> : null}{knowledgeError ? <p className="error-banner" role="alert">{knowledgeError}</p> : null}<div className="knowledge-list">{documents.length === 0 ? <p>暂无已管理文档。</p> : documents.map((document) => <article key={document.documentId}><div><strong>{document.sourceKey}</strong><span>{document.status} · {document.chunksCount} chunks · {document.contentLength} chars</span></div><button type="button" disabled={knowledgeBusy} onClick={() => void removeDocument(document.documentId)}>删除</button></article>)}</div><nav className="knowledge-pagination" aria-label="知识文档分页"><button className="outline-button" type="button" disabled={knowledgeBusy || documentPage.page <= 1} onClick={() => void refreshDocuments(documentPage.page - 1)}>上一页</button><span>第 {documentPage.page} / {Math.max(1, documentPage.totalPages)} 页，共 {documentPage.totalCount} 份</span><button className="outline-button" type="button" disabled={knowledgeBusy || documentPage.totalPages === 0 || documentPage.page >= documentPage.totalPages} onClick={() => void refreshDocuments(documentPage.page + 1)}>下一页</button></nav></>}</section> : null}
    </section>
  );
}
