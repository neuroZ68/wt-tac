import React from 'react';
import {
  ArrowUpCircle,
  CheckCircle2,
  Download,
  ExternalLink,
  Globe,
  RefreshCw,
  ShieldCheck,
  X,
} from 'lucide-react';
import { useTacStore } from '../store/useTacStore';
import { InfoTip } from './ui/InfoTip';

function installModeLabel(mode?: string): string {
  switch (mode) {
    case 'windows-installer':
      return 'Windows Installer';
    case 'windows-portable':
      return 'Windows Portable';
    case 'macos-app':
      return 'macOS App';
    case 'macos-portable':
      return 'macOS Portable';
    case 'linux-appimage':
      return 'Linux AppImage';
    case 'linux-portable':
      return 'Linux Portable';
    case 'linux-package':
      return 'Linux System Package';
    default:
      return mode || 'Desktop';
  }
}

export const UpdateModal: React.FC = () => {
  const open = useTacStore((s) => s.updateModalOpen);
  const setOpen = useTacStore((s) => s.setUpdateModalOpen);
  const st = useTacStore((s) => s.updateStatus);
  const appVersion = useTacStore((s) => s.appVersion);
  const launchMode = useTacStore((s) => s.launchMode);
  const checkForUpdates = useTacStore((s) => s.checkForUpdates);
  const applyUpdate = useTacStore((s) => s.applyUpdate);
  const openInBrowser = useTacStore((s) => s.openInBrowser);

  if (!open) return null;

  const busy =
    st?.state === 'checking' ||
    st?.state === 'downloading' ||
    st?.state === 'verifying' ||
    st?.state === 'installing' ||
    st?.state === 'restarting';

  const curVer = st?.currentVersion || appVersion || '1.2.0';

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/70 backdrop-blur-sm">
      <div
        className="w-full max-w-lg rounded-xl border shadow-2xl overflow-hidden flex flex-col"
        style={{
          backgroundColor: 'var(--panel)',
          borderColor: 'var(--border-strong)',
          color: 'var(--text)',
        }}
      >
        <div
          className="px-4 py-3 border-b flex items-center justify-between"
          style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}
        >
          <div className="flex items-center gap-2">
            <ArrowUpCircle className="w-4 h-4" style={{ color: st?.updateAvailable ? 'var(--accent-2)' : 'var(--accent)' }} />
            <div>
              <h2 className="text-sm font-bold tracking-wide">WT-TAC Software Updates</h2>
              <p className="text-[11px]" style={{ color: 'var(--muted)' }}>
                Installed: <code className="font-mono-tac">v{curVer}</code> · {installModeLabel(st?.installMode)}
              </p>
            </div>
          </div>
          <button
            onClick={() => setOpen(false)}
            className="p-1.5 rounded-lg border hover:opacity-80 cursor-pointer"
            style={{ borderColor: 'var(--border)', color: 'var(--muted)' }}
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="p-4 space-y-3 text-xs">
          {/* Status Summary */}
          <div
            className="p-3 rounded-lg border space-y-2"
            style={{
              backgroundColor: st?.updateAvailable ? 'rgba(57, 255, 136, 0.08)' : 'var(--surface)',
              borderColor: st?.updateAvailable ? 'var(--accent-2)' : st?.state === 'error' ? 'var(--danger)' : 'var(--border)',
            }}
          >
            <div className="flex items-center justify-between gap-2">
              <div className="font-bold flex items-center gap-1.5">
                {st?.updateAvailable ? (
                  <>
                    <Download className="w-4 h-4" style={{ color: 'var(--accent-2)' }} />
                    <span style={{ color: 'var(--accent-2)' }}>
                      Update available: v{st.latestVersion}
                    </span>
                  </>
                ) : st?.state === 'up_to_date' ? (
                  <>
                    <CheckCircle2 className="w-4 h-4" style={{ color: 'var(--accent-2)' }} />
                    <span>You are on the latest version (v{curVer})</span>
                  </>
                ) : st?.state === 'checking' ? (
                  <>
                    <RefreshCw className="w-4 h-4 animate-spin" style={{ color: 'var(--accent)' }} />
                    <span>Checking GitHub Releases...</span>
                  </>
                ) : st?.state === 'error' ? (
                  <span style={{ color: 'var(--danger)' }}>Update error</span>
                ) : (
                  <span>Ready to check for updates</span>
                )}
              </div>
              <span className="text-[10px] font-mono-tac" style={{ color: 'var(--muted)' }}>
                {st?.assetSize ? `${(st.assetSize / (1024 * 1024)).toFixed(1)} MB` : ''}
              </span>
            </div>

            {st?.error && (
              <div className="text-[11px] font-mono-tac break-words" style={{ color: 'var(--danger)' }}>
                {st.error}
              </div>
            )}

            {(st?.state === 'downloading' || st?.state === 'verifying' || st?.state === 'installing' || st?.state === 'restarting') && (
              <div className="space-y-1.5 pt-1">
                <div className="flex items-center justify-between text-[10px] font-mono-tac">
                  <span style={{ color: 'var(--accent)' }}>
                    {st.state === 'downloading' && `Downloading ${st.assetName || 'update'}...`}
                    {st.state === 'verifying' && 'Verifying SHA-256 signature...'}
                    {st.state === 'installing' && 'Installing update...'}
                    {st.state === 'restarting' && 'Restarting WT-TAC...'}
                  </span>
                  <span>{st.progressPct}%</span>
                </div>
                <div className="w-full h-2 rounded-full bg-slate-800 overflow-hidden">
                  <div
                    className="h-full transition-all duration-200"
                    style={{
                      width: `${Math.max(4, st.progressPct)}%`,
                      backgroundColor: 'var(--accent-2)',
                    }}
                  />
                </div>
              </div>
            )}

            <div className="flex items-center gap-1.5 text-[10px]" style={{ color: 'var(--muted)' }}>
              <ShieldCheck className="w-3.5 h-3.5 shrink-0" style={{ color: 'var(--accent-2)' }} />
              <span className="font-semibold" style={{ color: 'var(--text)' }}>SHA-256 Verified</span>
              <InfoTip
                title="Integrity Verification"
                content="Every download is verified against the official release SHA-256 checksum before replacing anything."
              />
            </div>
          </div>

          {/* Release Notes */}
          {st?.updateAvailable && st.releaseNotes && (
            <div
              className="p-3 rounded-lg border max-h-44 overflow-y-auto whitespace-pre-wrap text-[11px] leading-relaxed font-mono-tac"
              style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--text)' }}
            >
              {st.releaseNotes}
            </div>
          )}

          {/* Action Buttons */}
          <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
            <div className="flex items-center gap-2">
              <button
                onClick={() => void checkForUpdates()}
                disabled={busy}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border font-semibold cursor-pointer disabled:opacity-50"
                style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border-strong)', color: 'var(--text)' }}
              >
                <RefreshCw className={`w-3.5 h-3.5 ${st?.state === 'checking' ? 'animate-spin' : ''}`} />
                <span>Check Again</span>
              </button>
              {launchMode === 'native' && (
                <button
                  onClick={() => void openInBrowser()}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border font-semibold cursor-pointer"
                  style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--accent)' }}
                >
                  <Globe className="w-3.5 h-3.5" />
                  <span>Open in Browser</span>
                </button>
              )}
            </div>

            {st?.updateAvailable && st.canAutoInstall ? (
              <button
                onClick={() => void applyUpdate()}
                disabled={busy}
                className="flex items-center gap-1.5 px-4 py-1.5 rounded-lg font-bold cursor-pointer disabled:opacity-50"
                style={{ backgroundColor: 'var(--accent-2)', color: '#040810' }}
              >
                <Download className="w-3.5 h-3.5" />
                <span>Update &amp; Restart</span>
              </button>
            ) : st?.releaseUrl ? (
              <a
                href={st.releaseUrl}
                target="_blank"
                rel="noreferrer"
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg font-bold"
                style={{ backgroundColor: 'var(--accent)', color: '#040810' }}
              >
                <ExternalLink className="w-3.5 h-3.5" />
                <span>Open Release Page</span>
              </a>
            ) : null}
          </div>
        </div>
      </div>
    </div>
  );
};
