import { lazy, Suspense, useEffect, useState } from 'react';
import { getGame } from '../lib/api';
import type { AdminRoute } from '../lib/adminRoute';
import { CommunityAdmin } from './ChannelPicker';

const KnowledgeAdmin = lazy(() => import('./KnowledgeAdmin'));
const KnowledgeGraphPage = lazy(() => import('./KnowledgeGraphPage'));
const AdminObservabilityPage = lazy(() => import('./AdminObservabilityPage'));
const AdminEvalPage = lazy(() => import('./AdminEvalPage'));
const AdminCommunityPostsPage = lazy(() => import('./AdminCommunityPostsPage'));

type Props = AdminRoute & { onAskAssistant: (prompt: string) => void };

type ResolvedGame = { slug: string; name: string } | null;

function GameGraph({ game, onAskAssistant }: Pick<Props, 'game' | 'onAskAssistant'>) {
  const [resolved, setResolved] = useState<ResolvedGame | 'loading'>(game ? 'loading' : null);

  useEffect(() => {
    if (!game) {
      setResolved(null);
      return;
    }
    let active = true;
    setResolved('loading');
    getGame(game)
      .then((result) => {
        if (active) setResolved({ slug: result.slug, name: result.name });
      })
      .catch(() => {
        if (active) setResolved(null);
      });
    return () => {
      active = false;
    };
  }, [game]);

  if (resolved === 'loading') return <p role="status">正在定位游戏…</p>;
  return (
    <>
      {game && !resolved && <p role="status">未能定位游戏，已显示全局图谱。</p>}
      <KnowledgeGraphPage
        initialGameCode={resolved?.slug ?? ''}
        initialGameName={resolved?.name ?? ''}
        onAskAssistant={onAskAssistant}
      />
    </>
  );
}

export default function AdminTools({ page, game, onAskAssistant }: Props) {
  return (
    <Suspense fallback={<p role="status">正在加载…</p>}>
      {(page === 'channels' || page === 'topics') && <CommunityAdmin section={page} />}
      {page === 'posts' && <AdminCommunityPostsPage />}
      {page === 'knowledge' && <KnowledgeAdmin />}
      {page === 'graph' && <GameGraph key={game} game={game} onAskAssistant={onAskAssistant} />}
      {page === 'observability' && <AdminObservabilityPage />}
      {page === 'eval' && <AdminEvalPage />}
    </Suspense>
  );
}
