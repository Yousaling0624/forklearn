# 代码签名证书

`ForkLearn-code-signing.cer` 是当前 CI 使用的**公开证书**（只含公钥），用于核对与在本机信任签名者：

| 项 | 值 |
|---|---|
| Subject | `CN=ForkLearn, O=ForkLearn` |
| Thumbprint (SHA-1) | `8EA8A265D1F330B68FD0797C22D30BD94AE58306` |
| 密钥 | RSA 3072，SHA-256 |
| 用途 | Code Signing（Authenticode） |
| 有效期 | 2026-12-27 至 2031-12-27 |
| 类型 | 自签名 |

私钥保存在 PFX 中，只以 base64 形式存于 GitHub 仓库 Secrets（`WINDOWS_CERTIFICATE` 与 `WINDOWS_CERTIFICATE_PASSWORD`），本目录与仓库中**不包含**私钥。

## 核验产物

```powershell
Get-AuthenticodeSignature .\forklearn-setup-0.1.0-amd64.exe |
  Format-List Status, StatusMessage, SignerCertificate, TimeStamperCertificate
```

`SignerCertificate.Thumbprint` 应为上表指纹，且 `TimeStamperCertificate` 存在（DigiCert 时间戳）。

## 在本机信任（可选）

```powershell
Import-Certificate -FilePath .\certs\ForkLearn-code-signing.cer -CertStoreLocation Cert:\CurrentUser\Root
Import-Certificate -FilePath .\certs\ForkLearn-code-signing.cer -CertStoreLocation Cert:\CurrentUser\TrustedPublisher
```

之后本机系统中该证书签名的程序会显示为受信任。

## 更换为受信任证书

自签名证书无法让其他用户的 SmartScreen 自动放行。购买 OV/EV 代码签名证书（或启用 Azure Trusted Signing）后，导出为带密码的 PFX，更新两个 Secrets 即可：

```powershell
[Convert]::ToBase64String([IO.File]::ReadAllBytes("new-cert.pfx")) | Set-Content -NoNewline new-cert.b64
gh secret set WINDOWS_CERTIFICATE -R Yousaling0624/forklearn < new-cert.b64
gh secret set WINDOWS_CERTIFICATE_PASSWORD -R Yousaling0624/forklearn
```

工作流会自动读取新证书并校验其指纹，无需改代码。硬件令牌 / 云 HSM 证书可通过 `mygo.json` 的 `windows.signCommand` 接入。
