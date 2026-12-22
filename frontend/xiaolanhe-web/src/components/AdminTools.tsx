import { lazy, Suspense, useEffect, useState } from 'react';
import { getGame } from '../lib/api';
import type { AdminRoute } from '../lib/adminRoute';
import { CommunityAdmin } from './ChannelPicker';

const KnowledgeAdmin = lazy(() => import('./KnowledgeAdmin'));
const KnowledgeGraphPage = lazy(() => import('./KnowledgeGraphPage'));
const FlashSaleAdmin = lazy(() => import('./FlashSaleAdmin'));
const AdminObservabilityPage = lazy(() => import('./AdminObservabilityPage'));

type Props = AdminRoute & { ownerId: string; onAskAssistant: (prompt: string) => void };

function GameGraph({ game, onAskAssistant }: Pick<Props, 'game' | 'onAskAssistant'>) {
  const [label, setLabel] = useState<string | null>(game ? null : '');
  useEffect(() => {
    if (!game) return;
    let active = true;
    getGame(game)
      .then((result) => {
        if (active) setLabel(result.name);
      })
      .catch(() => {
        if (active) setLabel('');
      });
    return () => {
      active = false;
    };
  }, [game]);

  if (label === null) return <p role="status">正在定位游戏…</p>;
  return (
    <>
      {game && !label && <p role="status">未能定位游戏，已显示全局图谱。</p>}
      <KnowledgeGraphPage initialLabel={label} onAskAssistant={onAskAssistant} />
    </>
  );
}

export default function AdminTools({ page, game, ownerId, onAskAssistant }: Props) {
  return (
    <Suspense fallback={<p role="status">正在加载…</p>}>
      {(page === 'channels' || page === 'topics') && <CommunityAdmin section={page} />}
      {page === 'flash-sales' && <FlashSaleAdmin ownerId={ownerId} />}
      {page === 'knowledge' && <KnowledgeAdmin />}
      {page === 'graph' && <GameGraph key={game} game={game} onAskAssistant={onAskAssistant} />}
      {page === 'observability' && <AdminObservabilityPage />}
    </Suspense>
  );
}
