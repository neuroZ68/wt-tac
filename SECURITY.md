# Security, Verification & Code Signing Policy

## 100% Read-Only & Anti-Cheat Safe
WT-TAC is **strictly read-only** and open-source under the **Apache License 2.0**:
- Never injects DLLs, never attaches to the War Thunder process, and never reads or writes game memory.
- Only reads local `.wrpl` replay files and War Thunder's official built-in localhost web map API (`http://127.0.0.1:8111` — the same official endpoint used by WTRTI and War Thunder's own browser tactical map).
- Never sends your personal telemetry, IGN, or replay files to any external server. The only outbound network requests are optional GitHub Release update checks (`api.github.com/repos/neuroZ68/wt-tac/releases/latest`) and optional AI Copilot requests if you explicitly configure your own API key.

## Verifying Official Releases

Every official release binary on [GitHub Releases](https://github.com/neuroZ68/wt-tac/releases) is compiled **exclusively on GitHub-hosted runners** from public commits in this repository (never uploaded manually from a developer's PC) and ships with:

1. **GitHub Artifact Build Provenance Attestations (SLSA):**
   Verify cryptographically that an installer was built directly by GitHub Actions from `neuroZ68/wt-tac`:
   ```powershell
   gh attestation verify WT-TAC-Setup-1.4.0-windows-amd64.exe --repo neuroZ68/wt-tac
   ```
2. **SHA-256 Checksums (`SHA256SUMS.txt`):**
   ```powershell
   Get-FileHash .\WT-TAC-Setup-1.4.0-windows-amd64.exe -Algorithm SHA256
   ```
   Compare the output against the matching entry in `SHA256SUMS.txt` attached to the GitHub Release.
3. **In-App Auto-Updater Verification:**
   WT-TAC's built-in updater verifies every downloaded release archive/installer against `SHA256SUMS.txt` before applying any update.

## Windows Code Signing Policy

WT-TAC's release pipeline (`.github/workflows/release.yml`) supports automated, cloud-HSM Windows Authenticode signing for both `wt-tac.exe` and `WT-TAC-Setup-*.exe` with zero private keys stored on developer machines:

- **SignPath Foundation (Open Source Program):**
  When enabled (`vars.SIGNING_PROVIDER == 'signpath'`), official release artifacts built on GitHub-hosted runners are submitted via `signpath/github-action-submit-signing-request` and signed by the **SignPath Foundation** certificate (with approval policy restricted to tagged releases from `main`).
  - *Required repository configuration:*
    - Variable `SIGNING_PROVIDER` = `signpath`
    - Secret `SIGNPATH_API_TOKEN`
    - Secret `SIGNPATH_ORG_ID`
    - Variable `SIGNPATH_PROJECT_SLUG` (default: `wt-tac`)
    - Variable `SIGNPATH_POLICY_SLUG` (default: `release-signing`)
- **Microsoft Artifact Signing (formerly Azure Trusted Signing):**
  When enabled (`vars.SIGNING_PROVIDER == 'azure'`), official release artifacts are signed in CI via `azure/artifact-signing-action`.
  - *Required repository configuration:*
    - Variable `SIGNING_PROVIDER` = `azure`
    - Secrets `AZURE_TENANT_ID`, `AZURE_CLIENT_ID`, `AZURE_CLIENT_SECRET`
    - Variables `AZURE_SIGNING_ENDPOINT`, `AZURE_SIGNING_ACCOUNT`, `AZURE_SIGNING_CERT_PROFILE`

Until a trusted Authenticode certificate provider is active on a given release tag, Windows SmartScreen may show *"Windows protected your PC"* on newly published versions — you can verify the exact binary via `gh attestation verify` and `SHA256SUMS.txt` above, or build directly from source.

## Reporting a Vulnerability
Please open a private security advisory under **Security → Advisories → Report a vulnerability** on GitHub (`https://github.com/neuroZ68/wt-tac/security/advisories/new`).
