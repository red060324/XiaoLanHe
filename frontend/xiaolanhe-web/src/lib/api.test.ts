import { beforeEach, describe, expect, it, vi } from 'vitest';
import {
  activateAdminFlashSale,
  cancelAdminFlashSale,
  claimCoupon,
  clearAssistantProfile,
  clearInferredPreferences,
  createAdminFlashSale,
  createCommunityPost,
  createKnowledgeDocument,
  createOrder,
  fetchKnowledgeGraph,
  fetchKnowledgeGraphLabels,
  getFlashSaleRequest,
  getAdminFlashSale,
  getAssistantProfile,
  getKnowledgeTrack,
  getMe,
  watchAdminDenials,
  listAllGames,
  listCommunityPosts,
  listAdminFlashSales,
  listCouponClaims,
  listDeals,
  listFlashSales,
  listGames,
  listKnowledgeDocuments,
  listOrders,
  logout,
  payOrder,
  reserveFlashSale,
  replaceAssistantProfile,
  sendChatMessage,
  setCommunityReaction,
  streamChatMessage,
  updateAdminFlashSale
} from './api';

const fetchMock = vi.fn();

beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
});


describe.each(['message', 'stream'])('chat admission over %s', (transport) => {
  function send(status: number, code: string, reason?: string, retry: string | null = '1') {
    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ error: { code, fields: { reason }, message: 'opaque' } }), {
      status, headers: retry === null ? {} : { 'Retry-After': retry }
    }));
    const question = { message: 'question' };
    return transport === 'message' ? sendChatMessage(question) : streamChatMessage(question, vi.fn());
  }

  it.each([
    ['minute', '提问太快，请在 1 秒后重试'],
    ['day', '今天的提问次数已用完，北京时间零点恢复'],
    ['concurrency', '正在处理其他请求，请稍后再试'],
    ['capacity', '服务繁忙，请在 1 秒后重试']
  ])('keeps %s independent of the retry interval', async (reason, message) => {
    await expect(send(429, 'ai_rate_limited', reason)).rejects.toMatchObject({
      message, reason, status: 429, code: 'ai_rate_limited', retryAfter: 1
    });
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('validates the interval and reason, and keeps other failures distinct', async () => {
    for (const retry of [null, '-1', '0', '86401', '2s', '1.1', '1e2']) {
      await expect(send(429, 'ai_rate_limited', 'day', retry)).rejects.toMatchObject({
        message: '暂时无法提问，请稍后重试', retryAfter: undefined
      });
    }
    await expect(send(429, 'ai_rate_limited', 'internal')).rejects.toMatchObject({
      message: '暂时无法提问，请稍后重试', reason: undefined
    });
    await expect(send(429, 'ai_rate_limited', 'day', '86400')).rejects.toMatchObject({ retryAfter: 86400 });
    await expect(send(503, 'ai_quota_unavailable')).rejects.toMatchObject({ message: '服务暂时不可用，请稍后重试', status: 503 });
    for (const status of [403, 429, 503]) {
      await expect(send(status, 'unavailable')).rejects.toMatchObject({ message: 'opaque', status });
    }
  });
});

describe('account API', () => {
  it('returns the authenticated user', async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({ user: { id: '1', username: 'player', displayName: 'Player', role: 'user' } }), { status: 200 }));
    await expect(getMe()).resolves.toMatchObject({ username: 'player' });
    expect(fetchMock).toHaveBeenCalledWith('/api/me', expect.objectContaining({ credentials: 'include' }));
  });

  it('does not disguise a dependency failure as an anonymous session', async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({ error: { message: 'authentication is unavailable' } }), { status: 503 }));
    await expect(getMe()).rejects.toThrow('authentication is unavailable');
  });

  it('reports logout failure instead of clearing local identity', async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({ error: { message: 'logout is unavailable' } }), { status: 503 }));
    await expect(logout()).rejects.toThrow('logout is unavailable');
  });
});

describe('catalog API', () => {
  it('encodes the query and returns games', async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({ items: [{ id: '1', slug: 'demo', name: 'Demo', summary: '', owned: false }] }), { status: 200 }));
    await expect(listGames(' demo game ')).resolves.toHaveLength(1);
    expect(fetchMock).toHaveBeenCalledWith('/api/games?query=demo+game', expect.objectContaining({ credentials: 'include' }));
  });
});

describe('assistant API', () => {
  it('surfaces the shared server error message for REST and SSE', async () => {
    const body = JSON.stringify({ error: { message: 'assistant unavailable' } });
    fetchMock.mockResolvedValueOnce(new Response(body, { status: 503 }));
    await expect(sendChatMessage({ message: 'help' })).rejects.toMatchObject({ message: 'assistant unavailable' });

    fetchMock.mockResolvedValueOnce(new Response(body, { status: 503 }));
    await expect(streamChatMessage({ message: 'help' }, vi.fn())).rejects.toMatchObject({ message: 'assistant unavailable' });
  });

  it('streams message events and returns the canonical conversation ID', async () => {
    const onChunk = vi.fn();
    fetchMock.mockResolvedValue(new Response(
      'event: message\ndata: first\n\ndata: second\n\n',
      {
        status: 200,
        headers: {
          'Content-Type': 'text/event-stream',
          'X-Conversation-ID': 'f47ac10b-58cc-4372-a567-0e02b2c3d479'
        }
      }
    ));

    await expect(streamChatMessage({ message: 'help' }, onChunk)).resolves.toEqual({
      conversationId: 'f47ac10b-58cc-4372-a567-0e02b2c3d479'
    });
    expect(onChunk).toHaveBeenNthCalledWith(1, 'first');
    expect(onChunk).toHaveBeenNthCalledWith(2, 'second');
  });

  it('rejects an SSE error event instead of emitting its envelope as answer text', async () => {
    const onChunk = vi.fn();
    fetchMock.mockResolvedValue(new Response(
      'event: message\ndata: partial\n\n' +
      'event: error\ndata: {"error":{"code":"stream_failed","message":"assistant stream failed","requestId":"req-1"}}\n\n',
      { status: 200, headers: { 'Content-Type': 'text/event-stream' } }
    ));

    await expect(streamChatMessage({ message: 'help' }, onChunk)).rejects.toThrow('assistant stream failed');
    expect(onChunk).toHaveBeenCalledOnce();
    expect(onChunk).toHaveBeenCalledWith('partial');
  });

  it('uses a fixed message for a malformed SSE error event', async () => {
    const onChunk = vi.fn();
    fetchMock.mockResolvedValue(new Response(
      'event:error\ndata: provider secret detail\n\n',
      { status: 200, headers: { 'Content-Type': 'text/event-stream' } }
    ));

    await expect(streamChatMessage({ message: 'help' }, onChunk)).rejects.toThrow('assistant stream failed');
    expect(onChunk).not.toHaveBeenCalled();
  });

  it('rejects a successful response that contains no assistant content', async () => {
    fetchMock.mockResolvedValue(new Response('', {
      status: 200,
      headers: { 'Content-Type': 'text/event-stream' }
    }));

    await expect(streamChatMessage({ message: 'help' }, vi.fn())).rejects.toThrow('assistant stream returned no content');
  });
});

describe('assistant profile and LightRAG admin API', () => {
  it('loads, replaces, and clears the explicit profile', async () => {
    const profile = { favoriteGenres: ['rpg'], preferredPlatforms: ['pc'], defaultRegion: 'CN', preferredLanguages: ['zh-CN'], maxPriceMinor: 30000, currency: 'CNY' };
    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ profile }), { status: 200 }));
    await expect(getAssistantProfile()).resolves.toMatchObject({ defaultRegion: 'CN' });
    expect(fetchMock).toHaveBeenLastCalledWith('/api/me/assistant-profile', expect.objectContaining({ credentials: 'include' }));

    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ profile }), { status: 200 }));
    await replaceAssistantProfile(profile);
    expect(fetchMock).toHaveBeenLastCalledWith('/api/me/assistant-profile', expect.objectContaining({ method: 'PUT', body: JSON.stringify({ ...profile, autoMemoryEnabled: false }), credentials: 'include' }));

    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }));
    await clearInferredPreferences();
    expect(fetchMock).toHaveBeenLastCalledWith('/api/me/assistant-profile/inferred', expect.objectContaining({ method: 'DELETE', credentials: 'include' }));

    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }));
    await clearAssistantProfile();
    expect(fetchMock).toHaveBeenLastCalledWith('/api/me/assistant-profile', expect.objectContaining({ method: 'DELETE', credentials: 'include' }));
  });

  it('uses the asynchronous official LightRAG facade', async () => {
    const draft = { sourceType: 'guide', title: 'Guide', sourceUrl: '', gameCode: 'demo', regionCode: 'CN', patchVersion: '1.0', contentText: 'body' };
    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ trackId: 'track-1', sourceKey: 'xlh-source.txt', status: 'accepted' }), { status: 202 }));
    await expect(createKnowledgeDocument(draft)).resolves.toMatchObject({ trackId: 'track-1' });
    expect(fetchMock).toHaveBeenLastCalledWith('/api/knowledge/documents', expect.objectContaining({ method: 'POST', body: JSON.stringify(draft), credentials: 'include' }));

    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ trackId: 'track-1', documents: [], totalCount: 0, statusCounts: {} }), { status: 200 }));
    await getKnowledgeTrack('track/1');
    expect(fetchMock).toHaveBeenLastCalledWith('/api/admin/knowledge/tracks/track%2F1', expect.objectContaining({ credentials: 'include' }));

    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ items: [], page: 1, pageSize: 20, totalCount: 0, totalPages: 0 }), { status: 200 }));
    await listKnowledgeDocuments(2);
    expect(fetchMock).toHaveBeenLastCalledWith('/api/admin/knowledge/documents?page=2&pageSize=20&sortField=updatedAt&sortDirection=desc', expect.objectContaining({ credentials: 'include' }));
  });

  it('paginates listAllGames beyond 20 items, deduplicates, and stops on repeated cursors', async () => {
    const page1 = Array.from({ length: 20 }, (_, i) => ({ id: String(i + 1), slug: `game-${i + 1}`, name: `Game ${i + 1}` }));
    const page2 = [
      { id: '20', slug: 'game-20', name: 'Game 20 Duplicate' },
      ...Array.from({ length: 5 }, (_, i) => ({ id: String(i + 21), slug: `game-${i + 21}`, name: `Game ${i + 21}` }))
    ];
    fetchMock
      .mockResolvedValueOnce(new Response(JSON.stringify({ items: page1, nextCursor: 'cur-2' }), { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ items: page2, nextCursor: 'cur-2' }), { status: 200 }));

    const all = await listAllGames();
    expect(all).toHaveLength(25);
    expect(all[24]?.slug).toBe('game-25');
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(fetchMock).toHaveBeenNthCalledWith(1, '/api/games?limit=50', expect.objectContaining({ credentials: 'include' }));
    expect(fetchMock).toHaveBeenNthCalledWith(2, '/api/games?limit=50&cursor=cur-2', expect.objectContaining({ credentials: 'include' }));
  });

  it('passes optional gameCode and includeHistorical to knowledge graph endpoints', async () => {
    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ items: ['催化剂'], totalCount: 1 }), { status: 200 }));
    await fetchKnowledgeGraphLabels('催化', 24, undefined, 'slay-the-spire');
    expect(fetchMock).toHaveBeenLastCalledWith(
      '/api/knowledge/graph/labels?q=%E5%82%AC%E5%8C%96&limit=24&gameCode=slay-the-spire',
      expect.objectContaining({ credentials: 'include' })
    );

    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ label: '*', nodes: [], edges: [], isTruncated: false }), { status: 200 }));
    await fetchKnowledgeGraph('*', 2, 150, undefined, { gameCode: 'slay-the-spire', includeHistorical: false });
    expect(fetchMock).toHaveBeenLastCalledWith(
      '/api/knowledge/graph?label=*&maxDepth=2&maxNodes=150&gameCode=slay-the-spire',
      expect.objectContaining({ credentials: 'include' })
    );

    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ label: '*', nodes: [], edges: [], isTruncated: false }), { status: 200 }));
    await fetchKnowledgeGraph('*', 2, 150, undefined, { gameCode: 'slay-the-spire', includeHistorical: true });
    expect(fetchMock).toHaveBeenLastCalledWith(
      '/api/knowledge/graph?label=*&maxDepth=2&maxNodes=150&gameCode=slay-the-spire&includeHistorical=true',
      expect.objectContaining({ credentials: 'include' })
    );
  });
});

describe('commerce API', () => {
  it('lists and gets admin flash sales including drafts', async () => {
    const flashSale = {
      id: '41', code: 'AUTUMN-DELUXE', gameSlug: 'demo', gameName: 'Demo', editionId: '7', editionName: 'Deluxe',
      region: 'CN', currency: 'CNY', salePriceMinor: 9900, totalStock: 100, paymentTimeoutSeconds: 900,
      status: 'draft', startsAt: '2026-09-10T12:00:00Z', endsAt: '2026-09-10T13:00:00Z', availability: 'unavailable'
    };
    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ items: [flashSale], nextCursor: 'draft page' }), { status: 200 }));
    await expect(listAdminFlashSales('admin page')).resolves.toMatchObject({ items: [{ status: 'draft', totalStock: 100 }], nextCursor: 'draft page' });
    expect(fetchMock).toHaveBeenLastCalledWith('/api/admin/flash-sales?cursor=admin+page', expect.objectContaining({ credentials: 'include' }));

    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ flashSale }), { status: 200 }));
    await expect(getAdminFlashSale('41/42')).resolves.toMatchObject({ id: '41', paymentTimeoutSeconds: 900 });
    expect(fetchMock).toHaveBeenLastCalledWith('/api/admin/flash-sales/41%2F42', expect.objectContaining({ credentials: 'include' }));
  });

  it('creates and updates admin flash-sale drafts with the complete commercial payload', async () => {
    const draft = {
      code: 'AUTUMN-DELUXE', editionId: '7', region: 'CN', currency: 'CNY', salePriceMinor: 9900, totalStock: 100,
      startsAt: '2026-09-10T12:00:00.000Z', endsAt: '2026-09-10T13:00:00.000Z', paymentTimeoutSeconds: 900
    };
    const flashSale = { ...draft, id: '41', gameSlug: 'demo', gameName: 'Demo', editionName: 'Deluxe', status: 'draft', availability: 'unavailable' };
    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ flashSale }), { status: 201 }));
    await expect(createAdminFlashSale(draft)).resolves.toMatchObject({ id: '41' });
    expect(fetchMock).toHaveBeenLastCalledWith('/api/admin/flash-sales', expect.objectContaining({
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(draft), credentials: 'include'
    }));

    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ flashSale }), { status: 200 }));
    await updateAdminFlashSale('41/42', draft);
    expect(fetchMock).toHaveBeenLastCalledWith('/api/admin/flash-sales/41%2F42', expect.objectContaining({
      method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(draft), credentials: 'include'
    }));
  });

  it('activates and cancels admin flash sales with empty request bodies', async () => {
    const flashSale = { id: '41', code: 'AUTUMN-DELUXE', totalStock: 100, paymentTimeoutSeconds: 900 };
    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ flashSale: { ...flashSale, status: 'active' } }), { status: 200 }));
    await activateAdminFlashSale('41/42');
    expect(fetchMock).toHaveBeenLastCalledWith('/api/admin/flash-sales/41%2F42/activate', { method: 'POST', credentials: 'include' });
    expect(fetchMock.mock.calls.at(-1)?.[1]).not.toHaveProperty('body');

    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ flashSale: { ...flashSale, status: 'cancelled' } }), { status: 200 }));
    await cancelAdminFlashSale('41/42');
    expect(fetchMock).toHaveBeenLastCalledWith('/api/admin/flash-sales/41%2F42/cancel', { method: 'POST', credentials: 'include' });
    expect(fetchMock.mock.calls.at(-1)?.[1]).not.toHaveProperty('body');
  });

  it('encodes deal and order cursors', async () => {
    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ items: [], nextCursor: 'deal-next' }), { status: 200 }));
    await expect(listDeals('42', 'deal page')).resolves.toMatchObject({ nextCursor: 'deal-next' });
    expect(fetchMock).toHaveBeenLastCalledWith('/api/deals?gameId=42&cursor=deal+page', expect.objectContaining({ credentials: 'include' }));

    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ items: [], nextCursor: 'order-next' }), { status: 200 }));
    await expect(listOrders('order page')).resolves.toMatchObject({ nextCursor: 'order-next' });
    expect(fetchMock).toHaveBeenLastCalledWith('/api/orders?cursor=order+page', expect.objectContaining({ credentials: 'include' }));
  });

  it('loads available coupon claims with a cursor', async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({ items: [], nextCursor: 'claim-next' }), { status: 200 }));

    await expect(listCouponClaims('claim page')).resolves.toMatchObject({ nextCursor: 'claim-next' });
    expect(fetchMock).toHaveBeenCalledWith('/api/coupon-claims?cursor=claim+page', expect.objectContaining({ credentials: 'include' }));
  });

  it('sends idempotency keys without inventing request bodies', async () => {
    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ claim: { id: '9' }, replayed: false }), { status: 201 }));
    await claimCoupon('WELCOME 20', 'claim-key.01');
    expect(fetchMock).toHaveBeenLastCalledWith('/api/coupons/WELCOME%2020/claims', expect.objectContaining({
      method: 'POST', headers: { 'Idempotency-Key': 'claim-key.01' }, credentials: 'include'
    }));

    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ order: { orderNo: 'ord_1' }, replayed: false }), { status: 200 }));
    await payOrder('ord/1', 'payment-key.01');
    expect(fetchMock).toHaveBeenLastCalledWith('/api/orders/ord%2F1/payments/sandbox', expect.objectContaining({
      method: 'POST', headers: { 'Idempotency-Key': 'payment-key.01' }, credentials: 'include'
    }));
  });

  it('creates an order from edition identity without a client price', async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({ order: { orderNo: 'ord_1' }, replayed: false }), { status: 201 }));
    await createOrder({ editionId: '12', region: 'GLOBAL', currency: 'USD', couponClaimId: '9' }, 'order-key.01');
    expect(fetchMock).toHaveBeenCalledWith('/api/orders', expect.objectContaining({
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'Idempotency-Key': 'order-key.01' },
      body: JSON.stringify({ editionId: '12', region: 'GLOBAL', currency: 'USD', couponClaimId: '9' }),
      credentials: 'include'
    }));
  });

  it('lists, reserves, and polls a flash-sale request without a request body', async () => {
    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ items: [], nextCursor: 'flash-next' }), { status: 200 }));
    await expect(listFlashSales('flash page')).resolves.toMatchObject({ nextCursor: 'flash-next' });
    expect(fetchMock).toHaveBeenLastCalledWith('/api/flash-sales?cursor=flash+page', expect.objectContaining({ credentials: 'include' }));

    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ request: { requestId: 'fsr_15_0123456789abcdef0123456789abcdef', status: 'queued' }, replayed: false }), { status: 202 }));
    await reserveFlashSale('41/42', 'flash-sale:key.01');
    expect(fetchMock).toHaveBeenLastCalledWith('/api/flash-sales/41%2F42/reservations', expect.objectContaining({
      method: 'POST', headers: { 'Idempotency-Key': 'flash-sale:key.01' }, credentials: 'include'
    }));

    const controller = new AbortController();
    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ request: { requestId: 'fsr_15_0123456789abcdef0123456789abcdef', status: 'order_ready' } }), { status: 200 }));
    await expect(getFlashSaleRequest('fsr/41', controller.signal)).resolves.toMatchObject({ status: 'order_ready' });
    expect(fetchMock).toHaveBeenLastCalledWith('/api/flash-sale-requests/fsr%2F41', expect.objectContaining({
      credentials: 'include', signal: controller.signal
    }));
  });
});

describe('community API', () => {
  it('encodes feed filters and returns a cursor page', async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({ items: [], nextCursor: 'next' }), { status: 200 }));

    await expect(listCommunityPosts('42', 'next page')).resolves.toEqual({ items: [], nextCursor: 'next' });
    expect(fetchMock).toHaveBeenCalledWith('/api/community/posts?gameId=42&cursor=next+page', expect.objectContaining({ credentials: 'include' }));
  });

  it('creates a post with JSON and returns the post payload', async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({ post: { id: '9', title: 'Guide' } }), { status: 201 }));

    await expect(createCommunityPost({ gameId: '42', title: 'Guide', content: 'Route' })).resolves.toMatchObject({ id: '9', title: 'Guide' });
    expect(fetchMock).toHaveBeenCalledWith('/api/community/posts', expect.objectContaining({
      method: 'POST',
      body: JSON.stringify({ gameId: '42', title: 'Guide', content: 'Route' }),
      credentials: 'include'
    }));
  });

  it('uses the requested reaction operation', async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({ reactionCounts: { like: 1, helpful: 0, funny: 0 }, viewerReactions: ['like'] }), { status: 200 }));

    await setCommunityReaction('9', 'like', true);
    expect(fetchMock).toHaveBeenCalledWith('/api/community/posts/9/reactions/like', expect.objectContaining({ method: 'PUT', credentials: 'include' }));
  });
});

describe('chat SSE streaming with deepSearch progress and citations', () => {
  it('parses interleaved progress, message chunks, and citations frames', async () => {
    const encoder = new TextEncoder();
    const sseStream = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(
          encoder.encode(
            'event: progress\ndata: {"stepId":"s1","phase":"decompose","status":"done","round":0,"title":"已拆解子问题"}\n\n' +
              'event: progress\ndata: {"stepId":"s1","phase":"decompose","status":"done","round":0,"title":"已拆解为 2 个子问题"}\n\n'
          )
        );
        controller.enqueue(
          encoder.encode(
            'event: message\ndata: 紫云山进入条件 [1]\n\n' +
              'event: citations\ndata: [{"index":1,"id":"ev_1","source":"web","title":"紫云山攻略","url":"https://www.gamersky.com/ziyun","domain":"gamersky.com"}]\n\n'
          )
        );
        controller.close();
      }
    });

    fetchMock.mockResolvedValue(
      new Response(sseStream, {
        status: 200,
        headers: {
          'Content-Type': 'text/event-stream',
          'X-Conversation-ID': '550e8400-e29b-41d4-a716-446655440000'
        }
      })
    );

    const chunks: string[] = [];
    const progressEvents: string[] = [];
    let receivedCitationsCount = 0;

    const result = await streamChatMessage(
      { sessionId: '550e8400-e29b-41d4-a716-446655440000', message: '紫云山怎么进', deepSearch: true },
      (chunk) => chunks.push(chunk),
      undefined,
      {
        onProgress: (ev) => progressEvents.push(ev.title),
        onCitations: (items) => {
          receivedCitationsCount = items.length;
        }
      }
    );

    expect(chunks.join('')).toBe('紫云山进入条件 [1]');
    expect(progressEvents).toEqual(['已拆解子问题', '已拆解为 2 个子问题']);
    expect(receivedCitationsCount).toBe(1);
    expect(result.conversationId).toBe('550e8400-e29b-41d4-a716-446655440000');
    expect(result.progress).toHaveLength(1);
    expect(result.progress?.[0].title).toBe('已拆解为 2 个子问题');
    expect(result.citations?.[0].domain).toBe('gamersky.com');
  });
});

it('preserves the channel error code alongside the server message', async () => {
  const error = { code: 'channel_unavailable', message: 'channel unavailable' };
  fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ error }), { status: 404 }));
  await expect(createCommunityPost({ title: '标题', content: '正文' })).rejects.toMatchObject({ status: 404, ...error });
});

it('isolates late management failures from the next admin session', async () => {
  const old = vi.fn();
  const stop = watchAdminDenials(old);
  let release!: (response: Response) => void;
  fetchMock.mockReturnValueOnce(new Promise<Response>(resolve => { release = resolve; }));
  const pending = listKnowledgeDocuments(1);
  const signal = fetchMock.mock.calls[0][1].signal;
  stop();
  expect(signal.aborted).toBe(true);
  const current = vi.fn();
  const cleanup = watchAdminDenials(current);
  try {
    release(new Response('', { status: 403 }));
    await expect(pending).rejects.toMatchObject({ status: 403 });
    expect(old).not.toHaveBeenCalled();
    expect(current).not.toHaveBeenCalled();
    fetchMock.mockResolvedValueOnce(new Response('', { status: 401 }));
    await expect(listKnowledgeDocuments(1)).rejects.toMatchObject({ status: 401 });
    expect(current).toHaveBeenCalledTimes(1);
  } finally {
    cleanup();
  }
});
