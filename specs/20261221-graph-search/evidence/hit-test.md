# 图谱搜索的点击命中对照

基线 3d4eb113680c36d7b5f4a4b40dbf8470f9f4daab。原图中全局输入框显示星号，快捷标签“全局图谱”“1080p/30fps”“12 GB RAM”等覆盖下拉建议。期望前景建议可点选。这里的内存容量是标签文本。

在独立无头 Chrome 加载基线 frontend/xiaolanhe-web/src/styles.css，构造 .xlh-kg-float-top-left，首个子元素 form.xlh-kg-search-bar 内的 .xlh-kg-search-input-wrap 含 input 和 .xlh-kg-suggestions 及十个建议按钮。form 后是 .xlh-kg-presets 和八个 .xlh-kg-preset-pill 按钮。用 document.elementFromPoint 查询首个胶囊与建议列表交集中心，检查命中元素属于哪一侧。

|CSS 像素|中心点|基线|仅列表 z-index 99999|恢复列表，父搜索栏 z-index 1|
|---|---|---|---|---|
|390 × 800|47.73, 88.99|胶囊|胶囊|建议|
|1280 × 800|47.73, 88.99|胶囊|胶囊|建议|

如果仅提高建议列表层级就能点到建议，则父级层叠解释不足。实测结果支持父级层叠解释。实验未加载完整 React、图谱和网络，不能证明真实页面、触摸、键盘或滚动行为，也不能证明改动后通过。移除胶囊后仍要在完整页面验证建议与其他工具的点击命中。
