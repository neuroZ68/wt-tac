import { translate, useLanguage } from './i18n';
import React, { useEffect } from 'react';
import { X } from 'lucide-react';
import { useTacStore } from './store/useTacStore';
import { TopBar } from './components/TopBar';
import { TacticalMapCanvas } from './components/TacticalMapCanvas';
import { StrategyDrawer } from './components/StrategyDrawer';
import { ReplayStudio } from './components/ReplayStudio';
import { MatchLibrary } from './components/MatchLibrary';
import { TrendsDashboard } from './components/TrendsDashboard';
import { LiveView } from './components/LiveView';
import { McpSetupModal } from './components/McpSetupModal';
import { AiCopilotPanel } from './components/AiCopilotPanel';
import { UpdateModal } from './components/UpdateModal';

export const App: React.FC = () => {
  const language = useLanguage();
  useEffect(() => {
    document.documentElement.lang = language;
    document.title = 'WT-TAC · ' + translate('AWACS Tactical & Replay Command Suite');
  }, [language]);

  const init = useTacStore((s) => s.init);
  const activeView = useTacStore((s) => s.ui.activeView);
  const toasts = useTacStore((s) => s.toasts);
  const dismissToast = useTacStore((s) => s.dismissToast);

  useEffect(() => {
    void init();
  }, [init]);

  return (
    <div
      className="h-[100dvh] w-screen flex flex-col overflow-hidden"
      style={{ backgroundColor: 'var(--bg)', color: 'var(--text)' }}
    >
      <TopBar />

      <main className={`flex-1 flex min-h-0 overflow-hidden relative ${activeView === 'tactical' ? '' : 'phone-safe-sides'}`}>
        {activeView === 'tactical' && (
          <>
            <TacticalMapCanvas />
            <StrategyDrawer />
          </>
        )}
        {activeView === 'replay' && <ReplayStudio />}
        {activeView === 'library' && <MatchLibrary />}
        {activeView === 'trends' && <TrendsDashboard />}
        {activeView === 'live' && <LiveView />}
      </main>

      <McpSetupModal />
      <AiCopilotPanel />
      <UpdateModal />

      {/* Live Toast Notifications (e.g. replay_indexed) */}
      {toasts.length > 0 && (
        <div className="phone-toasts fixed bottom-4 right-4 z-50 flex flex-col gap-2 max-w-sm">
          {toasts.map((t) => (
            <div
              key={t.id}
              className="p-3 rounded-lg border shadow-xl flex items-start justify-between gap-3 text-xs backdrop-blur-md"
              style={{
                backgroundColor: 'rgba(8, 16, 28, 0.94)',
                borderColor:
                  t.level === 'error'
                    ? '#ef4444'
                    : t.level === 'success'
                      ? '#34d399'
                      : 'var(--accent)',
                color: '#f8fafc',
              }}
            >
              <div>
                <div className="font-bold">{t.title}</div>
                {t.message && <div className="text-[11px] text-slate-300 mt-0.5">{t.message}</div>}
              </div>
              <button
                aria-label={translate('Dismiss notification')}
                onClick={() => dismissToast(t.id)}
                className="p-0.5 rounded hover:bg-white/10 cursor-pointer text-slate-400"
              >
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  );
};

export default App;
