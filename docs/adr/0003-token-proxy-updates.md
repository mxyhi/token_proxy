# 复用 Magpie 安装流程，以 GitHub 构建证明验证 Token Proxy 更新

Token Proxy 从本仓库 GitHub Latest 获取正式版和资产摘要，复用 Magpie 的下载重试、SHA-256 校验、暂存、替换、回滚及空闲重启。更新必须通过现有 Sigstore 验证器，证明文件由本仓库 `token-proxy-release.yml@refs/heads/main` 发布；证明缺失、无效或暂时不可读取都拒绝安装，因为这里没有上游 ed25519 签名作为第二信任来源。这样无需另行维护长期签名私钥，也不会接受 Magpie 官方包。该决定替代 ADR 0001 中的临时手动更新限制；已安装的旧版本仍需首次手动升级。
