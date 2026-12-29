const DEFAULT_API_BASE_URL = '';

export type CitationItem = {
  index: number;
  id: string;
  source: string;
  title: string;
  url?: string;
  domain?: string;
  snippet?: string;
};

export type SearchProgressEvent = {
  stepId: string;
  phase: string;
  status: string;
  round: number;
  title: string;
  detail?: string;
  domain?: string;
  count?: number;
};

export type StreamChatCallbacks = {
  onProgress?: (event: SearchProgressEvent) => void;
  onCitations?: (citations: CitationItem[]) => void;
};

export type ChatMessageRequest = {
  sessionId?: string;
  message: string;
  deepSearch?: boolean;
};

export type ChatMessageResponse = {
  sessionId: string;
  answer: string;
  citations?: CitationItem[];
  progress?: SearchProgressEvent[];
  createdAt: string;
};

export type User = {
  id: string;
  username: string;
  displayName: string;
  bio?: string;
  role: 'user' | 'admin';
};

export type AccountSession = {
  id: string;
  userAgent: string;
  clientIp: string;
  createdAt: string;
  lastSeenAt: string;
  expiresAt: string;
  isCurrent: boolean;
};

export type InferredPreferences = {
  favoriteGenres: string[];
  preferredPlatforms: string[];
  dislikedTags: string[];
  updatedAt?: string;
};

export type AssistantProfile = {
  favoriteGenres: string[];
  preferredPlatforms: string[];
  defaultRegion: string;
  preferredLanguages: string[];
  maxPriceMinor?: number;
  currency?: string;
  autoMemoryEnabled?: boolean;
  inferredPreferences?: InferredPreferences;
  updatedAt?: string;
};

export type KnowledgeDocumentDraft = {
  sourceType: string;
  title: string;
  sourceUrl: string;
  gameCode: string;
  regionCode: string;
  patchVersion: string;
  contentText: string;
};

export type KnowledgeAccepted = {
  trackId: string;
  sourceKey: string;
  status: string;
  replayed?: boolean;
};

export type KnowledgeDocument = {
  documentId: string;
  sourceKey: string;
  title?: string;
  gameCode?: string;
  status: string;
  contentLength: number;
  chunksCount: number;
  createdAt?: string;
  updatedAt?: string;
  failureCode?: string | null;
};

export type KnowledgeFetchedPage = {
  url: string;
  title: string;
  contentText: string;
  sourceType: string;
  extractor: string;
  suggestedGameCode?: string;
  truncated?: boolean;
};

export type KnowledgeTrack = {
  trackId: string;
  documents: KnowledgeDocument[];
  totalCount: number;
  statusCounts: Record<string, number>;
};

export type KnowledgeDocumentPage = {
  items: KnowledgeDocument[];
  page: number;
  pageSize: number;
  totalCount: number;
  totalPages: number;
};

export type Price = {
  amountMinor: number;
  currency: string;
  region: string;
};

export type Game = {
  id: string;
  slug: string;
  name: string;
  summary: string;
  description?: string;
  developer?: string;
  publisher?: string;
  releaseDate?: string;
  coverUrl?: string;
  owned: boolean;
  editions?: Array<{ id: string; code: string; name: string; description?: string; owned: boolean; price?: Price }>;
};

export type Deal = {
  id: string;
  code: string;
  name: string;
  discountType: 'fixed' | 'percentage';
  fixedMinor?: number;
  percentageBps?: number;
  currency: string;
  minimumMinor: number;
  remainingStock: number;
  perUserLimit: number;
  gameId?: string;
  editionId?: string;
  startsAt: string;
  endsAt: string;
  viewerClaimCount: number;
};

export type CouponClaim = {
  id: string;
  couponCode: string;
  status: 'claimed' | 'redeemed' | 'expired';
  claimedAt: string;
};

export type Order = {
  orderNo: string;
  status: 'pending_payment' | 'paid' | 'cancelled' | 'expired';
  currency: string;
  subtotalMinor: number;
  discountMinor: number;
  totalMinor: number;
  couponClaimId?: string;
  item: {
    editionId: string;
    gameSlug: string;
    gameName: string;
    editionCode: string;
    editionName: string;
    unitPriceMinor: number;
    region: string;
  };
  payment?: {
    provider: string;
    reference: string;
    status: string;
    amountMinor: number;
    createdAt: string;
  };
  createdAt: string;
  updatedAt: string;
};

export type FlashSale = {
  id: string;
  code: string;
  gameSlug: string;
  gameName: string;
  editionId: string;
  editionName: string;
  region: string;
  currency: string;
  salePriceMinor: number;
  status: 'draft' | 'active' | 'ended' | 'cancelled';
  startsAt: string;
  endsAt: string;
  availability: 'upcoming' | 'available' | 'exhausted' | 'ended' | 'cancelled' | 'unavailable';
};

export type AdminFlashSale = FlashSale & {
  totalStock: number;
  paymentTimeoutSeconds: number;
};

export type FlashSaleDraft = Pick<
  AdminFlashSale,
  'code' | 'editionId' | 'region' | 'currency' | 'salePriceMinor' | 'totalStock' | 'startsAt' | 'endsAt' | 'paymentTimeoutSeconds'
>;

export type FlashSaleRequest = {
  requestId: string;
  activityId: string;
  status: 'queued' | 'processing' | 'order_ready' | 'failed' | 'expired';
  orderNo: string;
  failureCode: string;
  paymentExpiresAt: string;
};

export type CommunityAuthor = {
  id: string;
  username: string;
  displayName: string;
};

export type CommunitySort = 'latest' | 'hot' | 'featured' | 'recommend';

export type Channel = {
  key: string; kind: 'game' | 'official'; name: string; iconUrl: string;
  enabled: boolean; followed: boolean; postCount: number; replyCount: number;
};
export type Topic = { name: string; official: boolean; count: number };
export type ContentOrigin = 'original' | 'repost' | 'official_notice';

export type CommunityPost = {
  channels?: Channel[];
  id: string;
  title: string;
  summary?: string;
  content: string;
  topics?: string[];
  contentOrigin?: ContentOrigin;
  sourceName?: string;
  sourceUrl?: string;
  sourcePublishedAt?: string;
  status: 'published' | 'hidden';
  author: CommunityAuthor;
  game?: { id: string; slug: string; name: string };
  viewCount?: number;
  commentCount: number;
  bookmarkCount?: number;
  viewerBookmarked?: boolean;
  isPinned?: boolean;
  isFeatured?: boolean;
  hotScore?: number;
  reactionCounts: Record<'like' | 'helpful' | 'funny', number>;
  viewerReactions: Array<'like' | 'helpful' | 'funny'>;
  createdAt: string;
  updatedAt: string;
};

export type AdminCommunityPostsFilter = {
  status?: '' | 'all' | 'published' | 'hidden';
  contentOrigin?: '' | ContentOrigin;
  channelKey?: string;
  query?: string;
  cursor?: string;
  limit?: number;
};

export type AdminPostUpdateInput = {
  title: string;
  summary: string;
  topics: string[];
  contentOrigin: ContentOrigin;
  sourceName: string;
  sourceUrl: string;
  sourcePublishedAt: string | null;
  status: 'published' | 'hidden';
};

export type CommunityComment = {
  id: string;
  postId: string;
  rootId?: string;
  replyToCommentId?: string;
  replyToUser?: CommunityAuthor;
  content: string;
  status: 'published' | 'hidden';
  author: CommunityAuthor;
  replyCount?: number;
  replies?: CommunityComment[];
  createdAt: string;
  updatedAt: string;
};

export type Page<T> = { items: T[]; nextCursor?: string };

function resolveApiBaseUrl(): string {
  const configured = import.meta.env.VITE_API_BASE_URL;
  return configured && configured.trim().length > 0 ? configured : DEFAULT_API_BASE_URL;
}

async function requestJSON<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await request(path, init);
  return response.json() as Promise<T>;
}

export class APIError extends Error {
  constructor(readonly status: number, message: string, readonly code?: string) {
    super(message);
  }
}

// A response from an earlier workspace must never invalidate a new session.
let adminSession: { notify: () => void; controller: AbortController } | undefined;

export function watchAdminDenials(notify: () => void) {
  const session = { notify, controller: new AbortController() };
  adminSession = session;
  return () => {
    session.controller.abort();
    if (adminSession === session) adminSession = undefined;
  };
}

async function request(path: string, init?: RequestInit): Promise<Response> {
  const session = /^\/api\/(admin\/|knowledge\/(graph|documents)|community\/(channels|topics)\?)/.test(path) ? adminSession : undefined;
  if (session) {
    const signal = session.controller.signal;
    init = { ...init, signal: init?.signal ? AbortSignal.any([signal, init.signal]) : signal };
  }
  const response = await fetch(`${resolveApiBaseUrl()}${path}`, { credentials: 'include', ...init });
  if (!response.ok) {
    if ((response.status === 401 || response.status === 403) && session && session === adminSession && !init?.signal?.aborted) {
      session.notify();
    }
    throw await responseError(response, `请求失败（${response.status}）`);
  }
  return response;
}

type AdmissionReason = 'minute' | 'day' | 'concurrency' | 'capacity';

export class ChatAdmissionError extends APIError {
  constructor(status: number, code: string, readonly reason?: AdmissionReason, readonly retryAfter?: number) {
    let message = '暂时无法提问，请稍后重试';
    if (retryAfter !== undefined) {
      if (status === 503) message = '服务暂时不可用，请稍后重试';
      else if (reason === 'minute') message = `提问太快，请在 ${retryAfter} 秒后重试`;
      else if (reason === 'day') message = '今天的提问次数已用完，北京时间零点恢复';
      else if (reason === 'concurrency') message = '正在处理其他请求，请稍后再试';
      else if (reason === 'capacity') message = `服务繁忙，请在 ${retryAfter} 秒后重试`;
    }
    super(status, message, code);
  }
}

async function responseError(response: Response, fallback: string): Promise<APIError> {
  const text = await response.text();
  try {
    const body = JSON.parse(text);
    const { message, code, fields } = body?.error ?? {};
    if ((response.status === 429 && code === 'ai_rate_limited') ||
        (response.status === 503 && code === 'ai_quota_unavailable')) {
      const raw = response.headers.get('Retry-After') ?? '';
      const delay = /^\d+$/.test(raw) ? Number(raw) : 0;
      const reason = fields?.reason;
      return new ChatAdmissionError(response.status, code,
        ['minute', 'day', 'concurrency', 'capacity'].includes(reason) ? reason : undefined,
        delay >= 1 && delay <= 86400 ? delay : undefined);
    }
    return new APIError(response.status, typeof message === 'string' ? message : fallback,
      typeof code === 'string' ? code : undefined);
  } catch {
    return new APIError(response.status, text || fallback);
  }
}

export async function getMe(): Promise<User | null> {
  try {
    const result = await requestJSON<{ user: User }>('/api/me');
    return result.user;
  } catch (error) {
    if (error instanceof APIError && error.status === 401) return null;
    throw error;
  }
}

export async function login(username: string, password: string): Promise<User> {
  const result = await requestJSON<{ user: User }>('/api/auth/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username, password })
  });
  return result.user;
}

export async function register(username: string, displayName: string, password: string): Promise<User> {
  const result = await requestJSON<{ user: User }>('/api/auth/register', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username, displayName, password })
  });
  return result.user;
}

export async function logout(): Promise<void> {
  await request('/api/auth/logout', { method: 'POST' });
}

export async function checkUsernameAvailable(
  username: string,
  signal?: AbortSignal
): Promise<{ available: boolean; reason?: string }> {
  const params = new URLSearchParams({ username });
  return requestJSON<{ available: boolean; reason?: string }>(`/api/auth/username-available?${params}`, { signal });
}

export async function updateAccountProfile(input: { displayName: string; bio: string }): Promise<User> {
  const result = await requestJSON<{ user: User }>('/api/account/profile', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input)
  });
  return result.user;
}

export async function changeAccountPassword(input: { currentPassword: string; newPassword: string }): Promise<void> {
  await request('/api/account/password', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input)
  });
}

export async function listAccountSessions(): Promise<AccountSession[]> {
  const result = await requestJSON<{ items: AccountSession[] }>('/api/account/sessions');
  return result.items ?? [];
}

export async function revokeAccountSession(id: string): Promise<void> {
  await request(`/api/account/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export async function revokeOtherAccountSessions(): Promise<void> {
  await request('/api/account/sessions/revoke-others', { method: 'POST' });
}

export async function getAssistantProfile(): Promise<AssistantProfile> {
  const result = await requestJSON<{ profile: AssistantProfile }>('/api/me/assistant-profile');
  return result.profile;
}

export async function replaceAssistantProfile(profile: AssistantProfile): Promise<AssistantProfile> {
  const payload = {
    favoriteGenres: profile.favoriteGenres,
    preferredPlatforms: profile.preferredPlatforms,
    defaultRegion: profile.defaultRegion,
    preferredLanguages: profile.preferredLanguages,
    maxPriceMinor: profile.maxPriceMinor,
    currency: profile.currency,
    autoMemoryEnabled: Boolean(profile.autoMemoryEnabled)
  };
  const result = await requestJSON<{ profile: AssistantProfile }>('/api/me/assistant-profile', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload)
  });
  return result.profile;
}

export async function clearAssistantProfile(): Promise<void> {
  await request('/api/me/assistant-profile', { method: 'DELETE' });
}

export async function clearInferredPreferences(): Promise<void> {
  await request('/api/me/assistant-profile/inferred', { method: 'DELETE' });
}

export async function createKnowledgeDocument(draft: KnowledgeDocumentDraft): Promise<KnowledgeAccepted> {
  return requestJSON<KnowledgeAccepted>('/api/knowledge/documents', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(draft)
  });
}

export async function fetchKnowledgeURL(url: string): Promise<KnowledgeFetchedPage> {
  return requestJSON<KnowledgeFetchedPage>('/api/admin/knowledge/fetch-url', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ url })
  });
}

export type AdminOpsWindow = 'today' | '7d' | '30d';

export type AdminOpsCoverage = 'no_samples' | 'uncollected' | 'partial' | 'complete';

export type AdminOpsAssistantStats = {
  totalAnswers: number;
  trackedAnswers: number;
  untrackedAnswers: number;
  degradedAnswers: number;
  degradedRate: number | null;
  coverage: AdminOpsCoverage;
};

export type AdminOpsDailyPoint = {
  date: string;
  newUsers: number;
  postsCreated: number;
  uniquePostAuthors: number;
  commentsCreated: number;
  assistant: AdminOpsAssistantStats;
};

export type AdminOpsOverview = {
  window: AdminOpsWindow;
  timezone: string;
  rangeStart: string;
  rangeEnd: string;
  generatedAt: string;
  summary: {
    newUsers: number;
    postsCreated: number;
    uniquePostAuthors: number;
    commentsCreated: number;
    assistant: AdminOpsAssistantStats;
  };
  stock: {
    publishedPosts: number;
    publishedComments: number;
  };
  days: AdminOpsDailyPoint[];
};

export async function getAdminOpsOverview(
  window: AdminOpsWindow = '7d',
  signal?: AbortSignal,
): Promise<AdminOpsOverview> {
  const params = new URLSearchParams({ window });
  return requestJSON<AdminOpsOverview>(`/api/admin/ops/overview?${params}`, { signal });
}

export async function getKnowledgeTrack(trackId: string, signal?: AbortSignal): Promise<KnowledgeTrack> {
  return requestJSON<KnowledgeTrack>(`/api/admin/knowledge/tracks/${encodeURIComponent(trackId)}`, { signal });
}

export async function listKnowledgeDocuments(page = 1): Promise<KnowledgeDocumentPage> {
  const params = new URLSearchParams({ page: String(page), pageSize: '20', sortField: 'updatedAt', sortDirection: 'desc' });
  return requestJSON<KnowledgeDocumentPage>(`/api/admin/knowledge/documents?${params}`);
}

export async function deleteKnowledgeDocument(documentId: string): Promise<void> {
  await request(`/api/admin/knowledge/documents/${encodeURIComponent(documentId)}`, { method: 'DELETE' });
}

export async function listGames(query = ''): Promise<Game[]> {
  const params = new URLSearchParams();
  if (query.trim()) params.set('query', query.trim());
  const result = await requestJSON<{ items: Game[] }>(`/api/games?${params}`);
  return result.items;
}

export async function listAllGames(signal?: AbortSignal): Promise<Game[]> {
  const maxPages = 20;
  const seenSlugs = new Set<string>();
  const seenCursors = new Set<string>();
  const all: Game[] = [];
  let cursor = '';

  for (let page = 0; page < maxPages; page += 1) {
    const params = new URLSearchParams({ limit: '50' });
    if (cursor) params.set('cursor', cursor);
    const result = await requestJSON<{ items?: Game[]; nextCursor?: string }>(`/api/games?${params}`, { signal });
    for (const game of result.items ?? []) {
      const key = game.slug || game.id;
      if (!key || seenSlugs.has(key)) continue;
      seenSlugs.add(key);
      all.push(game);
    }
    const next = (result.nextCursor ?? '').trim();
    if (!next || seenCursors.has(next)) {
      break;
    }
    seenCursors.add(next);
    cursor = next;
  }

  return all;
}

export async function getGame(slug: string): Promise<Game> {
  const result = await requestJSON<{ game: Game }>(`/api/games/${encodeURIComponent(slug)}`);
  return result.game;
}

export async function listDeals(gameId = '', cursor = ''): Promise<Page<Deal>> {
  const params = new URLSearchParams();
  if (gameId) params.set('gameId', gameId);
  if (cursor) params.set('cursor', cursor);
  return requestJSON<Page<Deal>>(`/api/deals?${params}`);
}

export async function claimCoupon(code: string, idempotencyKey: string): Promise<{ claim: CouponClaim; replayed: boolean }> {
  return requestJSON<{ claim: CouponClaim; replayed: boolean }>(`/api/coupons/${encodeURIComponent(code)}/claims`, {
    method: 'POST',
    headers: { 'Idempotency-Key': idempotencyKey }
  });
}

export async function listCouponClaims(cursor = ''): Promise<Page<CouponClaim>> {
  const params = new URLSearchParams();
  if (cursor) params.set('cursor', cursor);
  return requestJSON<Page<CouponClaim>>(`/api/coupon-claims?${params}`);
}

export async function createOrder(input: { editionId: string; region: string; currency: string; couponClaimId?: string }, idempotencyKey: string): Promise<{ order: Order; replayed: boolean }> {
  return requestJSON<{ order: Order; replayed: boolean }>('/api/orders', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'Idempotency-Key': idempotencyKey },
    body: JSON.stringify(input)
  });
}

export async function listOrders(cursor = ''): Promise<Page<Order>> {
  const params = new URLSearchParams();
  if (cursor) params.set('cursor', cursor);
  return requestJSON<Page<Order>>(`/api/orders?${params}`);
}

export async function listFlashSales(cursor = ''): Promise<Page<FlashSale>> {
  const params = new URLSearchParams();
  if (cursor) params.set('cursor', cursor);
  return requestJSON<Page<FlashSale>>(`/api/flash-sales?${params}`);
}

export async function listAdminFlashSales(cursor = ''): Promise<Page<AdminFlashSale>> {
  const params = new URLSearchParams();
  if (cursor) params.set('cursor', cursor);
  const query = params.toString();
  return requestJSON<Page<AdminFlashSale>>(`/api/admin/flash-sales${query ? `?${query}` : ''}`);
}

export async function getAdminFlashSale(activityId: string): Promise<AdminFlashSale> {
  const result = await requestJSON<{ flashSale: AdminFlashSale }>(`/api/admin/flash-sales/${encodeURIComponent(activityId)}`);
  return result.flashSale;
}

export async function createAdminFlashSale(draft: FlashSaleDraft): Promise<AdminFlashSale> {
  const result = await requestJSON<{ flashSale: AdminFlashSale }>('/api/admin/flash-sales', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(draft)
  });
  return result.flashSale;
}

export async function updateAdminFlashSale(activityId: string, draft: FlashSaleDraft): Promise<AdminFlashSale> {
  const result = await requestJSON<{ flashSale: AdminFlashSale }>(`/api/admin/flash-sales/${encodeURIComponent(activityId)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(draft)
  });
  return result.flashSale;
}

export async function activateAdminFlashSale(activityId: string): Promise<AdminFlashSale> {
  const result = await requestJSON<{ flashSale: AdminFlashSale }>(`/api/admin/flash-sales/${encodeURIComponent(activityId)}/activate`, { method: 'POST' });
  return result.flashSale;
}

export async function cancelAdminFlashSale(activityId: string): Promise<AdminFlashSale> {
  const result = await requestJSON<{ flashSale: AdminFlashSale }>(`/api/admin/flash-sales/${encodeURIComponent(activityId)}/cancel`, { method: 'POST' });
  return result.flashSale;
}

export async function reserveFlashSale(activityId: string, idempotencyKey: string): Promise<{ request: FlashSaleRequest; replayed: boolean }> {
  return requestJSON<{ request: FlashSaleRequest; replayed: boolean }>(`/api/flash-sales/${encodeURIComponent(activityId)}/reservations`, {
    method: 'POST',
    headers: { 'Idempotency-Key': idempotencyKey }
  });
}

export async function getFlashSaleRequest(requestId: string, signal?: AbortSignal): Promise<FlashSaleRequest> {
  const result = await requestJSON<{ request: FlashSaleRequest }>(`/api/flash-sale-requests/${encodeURIComponent(requestId)}`, { signal });
  return result.request;
}

export async function payOrder(orderNo: string, idempotencyKey: string): Promise<{ order: Order; replayed: boolean }> {
  return requestJSON<{ order: Order; replayed: boolean }>(`/api/orders/${encodeURIComponent(orderNo)}/payments/sandbox`, {
    method: 'POST',
    headers: { 'Idempotency-Key': idempotencyKey }
  });
}

export async function listCommunityPosts(
  gameId = '',
  cursor = '',
  topic = '',
  sort: CommunitySort | '' = '',
  query = '',
  bookmarked = false,
  featuredOnly = false
): Promise<Page<CommunityPost>> {
  const params = new URLSearchParams();
  if (gameId) params.set(gameId.includes(':') ? 'channelKey' : 'gameId', gameId);
  if (featuredOnly) params.set('featuredOnly', 'true');
  if (cursor) params.set('cursor', cursor);
  if (topic) params.set('topic', topic);
  if (sort) params.set('sort', sort);
  if (query.trim()) params.set('q', query.trim());
  if (bookmarked) params.set('bookmarked', 'true');
  return requestJSON<Page<CommunityPost>>(`/api/community/posts?${params}`);
}

export async function recordCommunityPostView(id: string): Promise<void> {
  await request(`/api/community/posts/${encodeURIComponent(id)}/view`, { method: 'POST' });
}

export async function setCommunityBookmark(
  postId: string,
  active: boolean
): Promise<{ bookmarked: boolean; bookmarkCount: number }> {
  return requestJSON<{ bookmarked: boolean; bookmarkCount: number }>(
    `/api/community/posts/${encodeURIComponent(postId)}/bookmark`,
    { method: active ? 'PUT' : 'DELETE' }
  );
}

export async function setCommunityPostFlags(
  postId: string,
  flags: { isPinned?: boolean; isFeatured?: boolean }
): Promise<CommunityPost> {
  const result = await requestJSON<{ post: CommunityPost }>(
    `/api/admin/community/posts/${encodeURIComponent(postId)}/flags`,
    {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(flags)
    }
  );
  return result.post;
}

export async function listAdminCommunityPosts(
  filter: AdminCommunityPostsFilter = {},
  signal?: AbortSignal
): Promise<Page<CommunityPost>> {
  const params = new URLSearchParams();
  if (filter.status && filter.status !== 'all') params.set('status', filter.status);
  if (filter.contentOrigin) params.set('contentOrigin', filter.contentOrigin);
  if (filter.channelKey?.trim()) params.set('channelKey', filter.channelKey.trim());
  if (filter.query?.trim()) params.set('q', filter.query.trim());
  if (filter.cursor) params.set('cursor', filter.cursor);
  if (filter.limit && filter.limit > 0) params.set('limit', String(filter.limit));
  const qs = params.toString();
  return requestJSON<Page<CommunityPost>>(`/api/admin/community/posts${qs ? `?${qs}` : ''}`, { signal });
}

export async function getAdminCommunityPost(id: string, signal?: AbortSignal): Promise<CommunityPost> {
  const result = await requestJSON<{ post: CommunityPost }>(
    `/api/admin/community/posts/${encodeURIComponent(id)}`,
    { signal }
  );
  return result.post;
}

export async function updateAdminCommunityPost(
  id: string,
  input: AdminPostUpdateInput,
  signal?: AbortSignal
): Promise<CommunityPost> {
  const result = await requestJSON<{ post: CommunityPost }>(
    `/api/admin/community/posts/${encodeURIComponent(id)}`,
    {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(input),
      signal
    }
  );
  return result.post;
}

export async function moderateCommunityPost(
  id: string,
  status: 'published' | 'hidden',
  signal?: AbortSignal
): Promise<CommunityPost> {
  const result = await requestJSON<{ post: CommunityPost }>(
    `/api/admin/community/posts/${encodeURIComponent(id)}/status`,
    {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ status }),
      signal
    }
  );
  return result.post;
}

export async function getCommunityPost(id: string): Promise<CommunityPost> {
  const result = await requestJSON<{ post: CommunityPost }>(`/api/community/posts/${encodeURIComponent(id)}`);
  return result.post;
}

export async function createCommunityPost(input: { channelKeys?: string[]; gameId?: string; title: string; content: string; topics?: string[] }): Promise<CommunityPost> {
  const result = await requestJSON<{ post: CommunityPost }>('/api/community/posts', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input)
  });
  return result.post;
}

export async function updateCommunityPost(id: string, input: { channelKeys?: string[]; gameId?: string; title: string; content: string; topics?: string[] }): Promise<CommunityPost> {
  const result = await requestJSON<{ post: CommunityPost }>(`/api/community/posts/${encodeURIComponent(id)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input)
  });
  return result.post;
}

export async function deleteCommunityPost(id: string): Promise<void> {
  await request(`/api/community/posts/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export type KnowledgeGraphNode = {
  id: string;
  label: string;
  entityType: string;
  descriptions: string[];
};

export type KnowledgeGraphEdge = {
  id: string;
  source: string;
  target: string;
  keywords: string;
  description: string;
  weight: number;
  validAt?: string;
  invalidAt?: string;
};

export type KnowledgeGraphResponse = {
  label: string;
  nodes: KnowledgeGraphNode[];
  edges: KnowledgeGraphEdge[];
  isTruncated: boolean;
};

export type KnowledgeGraphLabelsResponse = {
  items: string[];
  totalCount: number;
};

export type KnowledgeGraphOptions = {
  gameCode?: string;
  includeHistorical?: boolean;
};

export async function fetchKnowledgeGraphLabels(
  q = '',
  limit = 60,
  signal?: AbortSignal,
  gameCode = ''
): Promise<KnowledgeGraphLabelsResponse> {
  const params = new URLSearchParams();
  if (q.trim()) params.set('q', q.trim());
  if (limit > 0) params.set('limit', String(limit));
  if (gameCode.trim()) params.set('gameCode', gameCode.trim());
  return requestJSON<KnowledgeGraphLabelsResponse>(`/api/knowledge/graph/labels?${params}`, { signal });
}

export async function fetchKnowledgeGraph(
  label = '*',
  maxDepth = 2,
  maxNodes = 60,
  signal?: AbortSignal,
  options?: KnowledgeGraphOptions
): Promise<KnowledgeGraphResponse> {
  const params = new URLSearchParams();
  params.set('label', label.trim() || '*');
  params.set('maxDepth', String(maxDepth));
  params.set('maxNodes', String(maxNodes));
  const gameCode = options?.gameCode?.trim() ?? '';
  if (gameCode) params.set('gameCode', gameCode);
  if (options?.includeHistorical) params.set('includeHistorical', 'true');
  return requestJSON<KnowledgeGraphResponse>(`/api/knowledge/graph?${params}`, { signal });
}

export async function listCommunityComments(postId: string, cursor = '', rootId = ''): Promise<Page<CommunityComment>> {
  const params = new URLSearchParams();
  if (cursor) params.set('cursor', cursor);
  if (rootId) params.set('rootId', rootId);
  return requestJSON<Page<CommunityComment>>(`/api/community/posts/${encodeURIComponent(postId)}/comments?${params}`);
}

export async function createCommunityComment(
  postId: string,
  content: string,
  reply?: { rootId?: string; replyToCommentId?: string }
): Promise<CommunityComment> {
  const payload: Record<string, string> = { content };
  if (reply?.rootId) payload.rootId = reply.rootId;
  if (reply?.replyToCommentId) payload.replyToCommentId = reply.replyToCommentId;
  const result = await requestJSON<{ comment: CommunityComment }>(`/api/community/posts/${encodeURIComponent(postId)}/comments`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload)
  });
  return result.comment;
}

export async function updateCommunityComment(id: string, content: string): Promise<CommunityComment> {
  const result = await requestJSON<{ comment: CommunityComment }>(`/api/community/comments/${encodeURIComponent(id)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ content })
  });
  return result.comment;
}

export async function deleteCommunityComment(id: string): Promise<void> {
  await request(`/api/community/comments/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export async function setCommunityReaction(postId: string, type: 'like' | 'helpful' | 'funny', active: boolean): Promise<Pick<CommunityPost, 'reactionCounts' | 'viewerReactions'>> {
  return requestJSON<Pick<CommunityPost, 'reactionCounts' | 'viewerReactions'>>(`/api/community/posts/${encodeURIComponent(postId)}/reactions/${type}`, { method: active ? 'PUT' : 'DELETE' });
}

export async function sendChatMessage(payload: ChatMessageRequest): Promise<ChatMessageResponse> {
  const response = await fetch(`${resolveApiBaseUrl()}/api/chat/message`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json'
    },
    credentials: 'include',
    body: JSON.stringify(payload)
  });

  if (!response.ok) {
    throw await responseError(response, `Request failed with status ${response.status}`);
  }

  return response.json() as Promise<ChatMessageResponse>;
}

export async function streamChatMessage(
  payload: ChatMessageRequest,
  onChunk: (chunk: string) => void,
  signal?: AbortSignal,
  callbacks?: StreamChatCallbacks
): Promise<{ conversationId?: string; citations?: CitationItem[]; progress?: SearchProgressEvent[] }> {
  const response = await fetch(`${resolveApiBaseUrl()}/api/chat/stream`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'text/event-stream'
    },
    credentials: 'include',
    signal,
    body: JSON.stringify(payload)
  });

  if (!response.ok) {
    throw await responseError(response, `Stream request failed with status ${response.status}`);
  }
  if (!response.body) {
    throw new Error('assistant stream returned no content');
  }

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  let receivedMessageContent = false;
  let latestCitations: CitationItem[] | undefined;
  const progressSteps: SearchProgressEvent[] = [];
  const eventSeparatorPattern = /\r?\n\r?\n/;

  function flushEventBlock(block: string) {
    const lines = block.split(/\r?\n/);
    let eventType = 'message';
    const dataLines: string[] = [];

    for (const line of lines) {
      if (line.startsWith('event:')) {
        eventType = (line.startsWith('event: ') ? line.slice(7) : line.slice(6)).trim();
      } else if (line.startsWith('data:')) {
        dataLines.push(line.startsWith('data: ') ? line.slice(6) : line.slice(5));
      }
    }

    if (eventType === 'error') {
      const fallback = 'assistant stream failed';
      let message = fallback;
      try {
        const body = JSON.parse(dataLines.join('\n')) as { error?: { message?: unknown } } | null;
        const envelopeMessage = body?.error?.message;
        if (typeof envelopeMessage === 'string' && envelopeMessage.trim().length > 0) {
          message = envelopeMessage;
        }
      } catch {
        // Do not expose malformed or non-envelope stream error payloads.
      }
      throw new Error(message);
    }

    if (eventType === 'progress' && dataLines.length > 0) {
      try {
        const parsed = JSON.parse(dataLines.join('\n')) as SearchProgressEvent | null;
        if (parsed && typeof parsed.title === 'string') {
          const existingIndex = parsed.stepId
            ? progressSteps.findIndex((item) => item.stepId === parsed.stepId)
            : -1;
          if (existingIndex >= 0) {
            progressSteps[existingIndex] = parsed;
          } else {
            progressSteps.push(parsed);
          }
          callbacks?.onProgress?.(parsed);
        }
      } catch {
        // Ignore malformed progress event frames without failing answer synthesis.
      }
      return;
    }

    if (eventType === 'citations' && dataLines.length > 0) {
      try {
        const parsed = JSON.parse(dataLines.join('\n')) as CitationItem[] | null;
        if (Array.isArray(parsed)) {
          latestCitations = parsed;
          callbacks?.onCitations?.(parsed);
        }
      } catch {
        // Ignore malformed citations frames without dropping streamed answer text.
      }
      return;
    }

    if (eventType !== 'message' || dataLines.length === 0) {
      return;
    }

    const chunk = dataLines.join('\n');
    if (chunk.length > 0) {
      receivedMessageContent = true;
      onChunk(chunk);
    }
  }

  while (true) {
    const { done, value } = await reader.read();
    buffer += decoder.decode(value ?? new Uint8Array(), { stream: !done });

    let match = eventSeparatorPattern.exec(buffer);
    while (match) {
      const separator = match[0];
      const separatorIndex = match.index;
      const eventBlock = buffer.slice(0, separatorIndex);
      buffer = buffer.slice(separatorIndex + separator.length);
      flushEventBlock(eventBlock);
      match = eventSeparatorPattern.exec(buffer);
    }

    if (done) {
      break;
    }
  }

  const finalBlock = buffer.trim();
  if (finalBlock.length > 0) {
    flushEventBlock(finalBlock);
  }

  if (!receivedMessageContent) {
    throw new Error('assistant stream returned no content');
  }

  const conversationId = response.headers.get('X-Conversation-ID')?.trim();
  return {
    ...(conversationId ? { conversationId } : {}),
    ...(latestCitations ? { citations: latestCitations } : {}),
    ...(progressSteps.length > 0 ? { progress: progressSteps } : {})
  };
}

export type ChatFeedbackRating = 'up' | 'down' | 'none';
export type ChatFeedbackReason = '' | 'inaccurate' | 'missing_source' | 'bad_format' | 'off_topic' | 'other';

export async function submitChatFeedback(payload: {
  sessionId?: string;
  messageId: string;
  rating: ChatFeedbackRating;
  reason?: ChatFeedbackReason;
  comment?: string;
}): Promise<void> {
  const response = await fetch('/api/chat/feedback', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    credentials: 'same-origin',
    body: JSON.stringify(payload)
  });
  if (!response.ok) {
    throw new Error(`feedback HTTP ${response.status}`);
  }
}

export async function generateChatTitle(payload: {
  sessionId?: string;
  message: string;
  answer?: string;
}): Promise<string> {
  const response = await fetch('/api/chat/title', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    credentials: 'same-origin',
    body: JSON.stringify(payload)
  });
  if (!response.ok) {
    throw new Error(`title HTTP ${response.status}`);
  }
  const body = (await response.json()) as { title?: unknown } | null;
  if (typeof body?.title === 'string' && body.title.trim().length > 0) {
    return body.title.trim();
  }
  throw new Error('empty chat title');
}

export function listChannels(view: string, query = '', cursor = '', signal?: AbortSignal) {
  const params = new URLSearchParams({ view, query, cursor, limit: '20' });
  return requestJSON<Page<Channel>>(`/api/community/channels?${params}`, { signal });
}

export function listTopics(query = '', channelKey = '', signal?: AbortSignal) {
  const params = new URLSearchParams({ query, channelKey, limit: '50' });
  return requestJSON<Page<Topic>>(`/api/community/topics?${params}`, { signal });
}

export async function followChannel(key: string, on: boolean) {
  await request(`/api/community/channels/${key}/follow`, { method: on ? 'PUT' : 'DELETE' });
}

export function saveOfficialChannel(id: string, name: string, iconUrl: string, enabled: boolean) {
  return requestJSON<Channel>('/api/admin/community/channels' + (id ? '/' + id : ''), {
    method: id ? 'PUT' : 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name, iconUrl, enabled })
  });
}

export async function savePresets(topics: string[]) {
  await request('/api/admin/community/topic-presets', {
    method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ topics })
  });
}

export type AdminObservabilityDependency = {
  name: string;
  status: 'ok' | 'unavailable';
  latencyMs: number;
  errorClass?: string;
  checkedAt: string;
};

export type AdminObservabilityRouteStat = {
  method: string;
  route: string;
  total: number;
  status2xx: number;
  status3xx: number;
  status4xx: number;
  status5xx: number;
  p95LatencyMs: number;
};

export type UsageTokens = {
  input: string;
  cached: string;
  output: string;
  reasoning: string;
  total: string;
};

export type UsageSummary = {
  attempts: number;
  inFlight: number;
  finished: number;
  failed: number;
  validUsage: number;
  estimatedCalls: number;
  missingUsage: number;
  missingPrice: number;
  tokens: UsageTokens | null;
  pricedTokens: UsageTokens | null;
  costNanoCny: string | null;
  overflow: boolean;
};

type AdmissionGroup = {
  allowed: number;
  minute: number;
  day: number;
  concurrency: number;
  capacity: number;
  unavailable: number;
};

export type AIUsage = {
  since: string;
  priceBasis: {
    version: string;
    asOf: string;
    model: string;
    region: string;
    inputNanoCny: number;
    cachedNanoCny: number;
    outputNanoCny: number;
    answerSupported: boolean;
    structuredSupported: boolean;
  };
  total: UsageSummary;
  sources: Record<'chat' | 'title' | 'live_eval' | 'other', UsageSummary>;
  replySavings: {
    hits: number;
    estimatedHits: number;
    unknownHits: number;
    pricedTokens: UsageTokens | null;
    savedNanoCny: string | null;
    overflow: boolean;
  };
  admission: { enabled: boolean } & Record<'chat' | 'title' | 'search', AdmissionGroup>;
};

export type AdminObservabilityOverview = {
  generatedAt: string;
  aiUsage?: AIUsage;
  dependencies: AdminObservabilityDependency[];
  http: {
    totalRequests: number;
    status2xx: number;
    status3xx: number;
    status4xx: number;
    status5xx: number;
    p95LatencyMs: number;
    routes: AdminObservabilityRouteStat[];
  };
  postgres: {
    maxConnections: number;
    totalConnections: number;
    acquiredConnections: number;
    idleConnections: number;
    emptyAcquireCount: number;
    emptyAcquireWaitMs: number;
    canceledAcquireCount: number;
    appliedMigrations: number;
  };
  redis: {
    totalConns: number;
    idleConns: number;
    staleConns: number;
    hits: number;
    misses: number;
    timeouts: number;
  };
  lightrag: {
    searchCacheHit?: number;
    searchCacheMiss?: number;
    searchCacheBypass?: number;
    searchCacheError?: number;
    totalRequests: number;
    errorRequests: number;
    queriesTotal: number;
    queryP95Ms: number;
    healthy: boolean;
    pipelineActive: boolean;
    recoveryRequired: boolean;
    documents: Record<string, number>;
  };
  assistant: {
    replyCacheHit?: number;
    replyCacheMiss?: number;
    replyCacheBypass?: number;
    replyCacheError?: number;
    totalRuns: number;
    errorRuns: number;
    ttftP50Ms: number;
    ttftP95Ms: number;
    fallbacksTotal: number;
    fallbackByReason: Record<string, number>;
    feedbackUp: number;
    feedbackDown: number;
    webSearchOk: number;
    webSearchFallback: number;
    webSearchError: number;
    webFetchOk: number;
    webFetchError: number;
    webFetchSsrfBlocked: number;
  };
  model: {
    totalRequests: number;
    errorRequests: number;
    promptTokens: number;
    completionTokens: number;
    totalTokens: number;
  };
  runtime: {
    goroutines: number;
    heapAllocBytes: number;
    heapSysBytes: number;
    numGc: number;
    uptimeSeconds: number;
  };
  buffers: {
    logsBuffered: number;
    logsCapacity: number;
    logsDropped: number;
    logsEstimatedBytes: number;
    tracesBuffered: number;
    tracesCapacity: number;
    tracesInflight: number;
    tracesDropped: number;
    tracesEstimatedBytes: number;
    otelExportEnabled: boolean;
  };
};

export type AdminObservabilityLogLevel = 'all' | 'info' | 'warn' | 'error';

export type AdminObservabilityLogFilter = {
  level?: AdminObservabilityLogLevel;
  requestId?: string;
  traceId?: string;
  event?: string;
  limit?: number;
};

export type AdminObservabilityLogEntry = {
  seq: number;
  timestamp: string;
  level: string;
  message: string;
  event?: string;
  requestId?: string;
  traceId?: string;
  spanId?: string;
  attrs?: Record<string, string>;
};

export type AdminObservabilityLogPage = {
  items: AdminObservabilityLogEntry[];
  totalBuffered: number;
  capacity: number;
  droppedTotal: number;
  estimatedBytes: number;
};

export type AdminObservabilityTraceStatus = 'all' | 'ok' | 'error';

export type AdminObservabilityTraceFilter = {
  requestId?: string;
  traceId?: string;
  route?: string;
  status?: AdminObservabilityTraceStatus;
  limit?: number;
};

export type AdminObservabilityTraceSpan = {
  spanId: string;
  parentSpanId?: string;
  name: string;
  startTime: string;
  endTime: string;
  durationMs: number;
  status: string;
  errorClass?: string;
  attrs?: Record<string, string>;
};

export type AdminObservabilityTraceSummary = {
  traceId: string;
  requestId?: string;
  rootName: string;
  method?: string;
  route?: string;
  httpStatus?: number;
  status: string;
  startTime: string;
  endTime: string;
  durationMs: number;
  spanCount: number;
  truncatedSpans: number;
};

export type AdminObservabilityTracePage = {
  items: AdminObservabilityTraceSummary[];
  totalBuffered: number;
  capacity: number;
  inflightCount: number;
  droppedTotal: number;
  estimatedBytes: number;
};

export type AdminObservabilityTraceDetail = AdminObservabilityTraceSummary & {
  spans: AdminObservabilityTraceSpan[];
};

export function getAdminObservabilityOverview(signal?: AbortSignal) {
  return requestJSON<AdminObservabilityOverview>('/api/admin/observability/overview', { signal });
}

export function listAdminObservabilityLogs(filter: AdminObservabilityLogFilter = {}, signal?: AbortSignal) {
  const params = new URLSearchParams();
  if (filter.level && filter.level !== 'all') params.set('level', filter.level);
  if (filter.requestId?.trim()) params.set('requestId', filter.requestId.trim());
  if (filter.traceId?.trim()) params.set('traceId', filter.traceId.trim());
  if (filter.event?.trim()) params.set('event', filter.event.trim());
  if (filter.limit && filter.limit > 0) params.set('limit', String(filter.limit));
  const qs = params.toString();
  return requestJSON<AdminObservabilityLogPage>(`/api/admin/observability/logs${qs ? `?${qs}` : ''}`, { signal });
}

export function listAdminObservabilityTraces(filter: AdminObservabilityTraceFilter = {}, signal?: AbortSignal) {
  const params = new URLSearchParams();
  if (filter.requestId?.trim()) params.set('requestId', filter.requestId.trim());
  if (filter.traceId?.trim()) params.set('traceId', filter.traceId.trim());
  if (filter.route?.trim()) params.set('route', filter.route.trim());
  if (filter.status && filter.status !== 'all') params.set('status', filter.status);
  if (filter.limit && filter.limit > 0) params.set('limit', String(filter.limit));
  const qs = params.toString();
  return requestJSON<AdminObservabilityTracePage>(`/api/admin/observability/traces${qs ? `?${qs}` : ''}`, { signal });
}

export function getAdminObservabilityTrace(traceId: string, signal?: AbortSignal) {
  return requestJSON<AdminObservabilityTraceDetail>(
    `/api/admin/observability/traces/${encodeURIComponent(traceId.trim())}`,
    { signal },
  );
}

// --- Admin Eval Workbench (/api/admin/eval/*) ---

export type AdminEvalCaseType = 'assistant_e2e' | 'kb_recall' | 'web_extract' | 'preference_extract';
export type AdminEvalRunType = 'offline_suite' | 'live_batch' | 'live_single';
export type AdminEvalRunStatus = 'running' | 'completed' | 'failed' | 'cancelled';
export type AdminEvalBadcaseWindow = 'today' | '7d' | '30d';
export type AdminEvalBadcaseKind = 'all' | 'thumbs_down' | 'degraded';

export type AdminEvalCaseInput = {
  prompt?: string;
  deepSearch?: boolean;
  kbMode?: string;
  kbLimit?: number;
  gameCode?: string;
  regionCode?: string;
  url?: string;
  extractQuery?: string;
  dialogText?: string;
  summary?: string;
  priorGenres?: string[];
};

export type AdminEvalCaseExpected = {
  expectedTier?: string;
  expectedRoute?: string;
  expectedKeywords?: string[];
  minHits?: number;
  minChars?: number;
  expectedGenres?: string[];
  expectedPlatforms?: string[];
  expectedDisliked?: string[];
};

export type AdminEvalCase = {
  id: number;
  caseKey: string;
  title: string;
  caseType: AdminEvalCaseType;
  source: 'manual' | 'badcase' | 'seed';
  sourceRef?: string;
  input: AdminEvalCaseInput;
  expected: AdminEvalCaseExpected;
  tags: string[];
  createdAt: string;
  updatedAt: string;
};

export type AdminEvalJudgeScore = {
  faithfulness: number;
  relevance: number;
  completeness: number;
  average: number;
  rationale?: string;
  model?: string;
  error?: string;
};

export type AdminEvalRunItem = {
  id: number;
  runId: number;
  caseId?: number;
  caseKey: string;
  caseType: string;
  title: string;
  passed: boolean;
  latencyMs: number;
  metrics: Record<string, unknown>;
  judge?: AdminEvalJudgeScore;
  outputPreview?: string;
  errorClass?: string;
  createdAt: string;
};

export type AdminEvalRun = {
  id: number;
  runType: AdminEvalRunType;
  status: AdminEvalRunStatus;
  label: string;
  gitSha?: string;
  modelName?: string;
  enableJudge: boolean;
  totalCases: number;
  passedCases: number;
  passRate: number;
  summary: Record<string, unknown>;
  startedAt: string;
  finishedAt?: string;
  items?: AdminEvalRunItem[];
};

export type AdminEvalBadcaseSummary = {
  window: AdminEvalBadcaseWindow;
  rangeStart: string;
  rangeEnd: string;
  feedbackUp: number;
  feedbackDown: number;
  reasonCounts: Record<string, number>;
  totalAnswers: number;
  trackedAnswers: number;
  degradedAnswers: number;
  degradedRate: number | null;
};

export type AdminEvalBadcaseItem = {
  sourceRef: string;
  kind: string;
  feedbackId?: number;
  assistantMessageId?: number;
  reason?: string;
  comment?: string;
  degraded: boolean;
  degradeReasons?: string[];
  deepSearch: boolean;
  modelName?: string;
  citationCount: number;
  userPrompt: string;
  answerPreview: string;
  createdAt: string;
};

export type AdminEvalBadcaseList = {
  summary: AdminEvalBadcaseSummary;
  items: AdminEvalBadcaseItem[];
};

export type AdminEvalCompareItemDiff = {
  matchKey: string;
  caseKey: string;
  title: string;
  caseType: string;
  status: 'regressed' | 'improved' | 'unchanged' | 'added' | 'removed';
  basePassed?: boolean;
  targetPassed?: boolean;
  baseLatencyMs?: number;
  targetLatencyMs?: number;
  baseJudgeAvg?: number;
  targetJudgeAvg?: number;
};

export type AdminEvalComparison = {
  baseRun: AdminEvalRun;
  targetRun: AdminEvalRun;
  passRateDelta: number;
  avgLatencyMsDelta: number;
  judgeAvgDelta: number | null;
  regressedCount: number;
  improvedCount: number;
  unchangedCount: number;
  addedCount: number;
  removedCount: number;
  items: AdminEvalCompareItemDiff[];
};

export function listAdminEvalBadcases(
  params: { window?: AdminEvalBadcaseWindow; kind?: AdminEvalBadcaseKind; reason?: string; limit?: number } = {},
  signal?: AbortSignal,
) {
  const qs = new URLSearchParams();
  if (params.window) qs.set('window', params.window);
  if (params.kind) qs.set('kind', params.kind);
  if (params.reason?.trim()) qs.set('reason', params.reason.trim());
  if (params.limit && params.limit > 0) qs.set('limit', String(params.limit));
  const suffix = qs.toString();
  return requestJSON<AdminEvalBadcaseList>(`/api/admin/eval/badcases${suffix ? `?${suffix}` : ''}`, { signal });
}

export function promoteAdminEvalBadcase(input: {
  sourceRef: string;
  title?: string;
  prompt: string;
  deepSearch?: boolean;
  expectedKeywords?: string[];
  tags?: string[];
}) {
  return requestJSON<{ item: AdminEvalCase; alreadyExists: boolean }>('/api/admin/eval/badcases/promote', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
}

export function listAdminEvalCases(caseType?: AdminEvalCaseType | '', limit = 50, signal?: AbortSignal) {
  const qs = new URLSearchParams();
  if (caseType) qs.set('caseType', caseType);
  if (limit > 0) qs.set('limit', String(limit));
  const suffix = qs.toString();
  return requestJSON<{ items: AdminEvalCase[] }>(`/api/admin/eval/cases${suffix ? `?${suffix}` : ''}`, { signal });
}

export function createAdminEvalCase(input: {
  title: string;
  caseType: AdminEvalCaseType;
  input: AdminEvalCaseInput;
  expected?: AdminEvalCaseExpected;
  tags?: string[];
}) {
  return requestJSON<{ item: AdminEvalCase }>('/api/admin/eval/cases', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
}

export function deleteAdminEvalCase(caseId: number) {
  return request(`/api/admin/eval/cases/${caseId}`, { method: 'DELETE' });
}

export function runAdminEvalOffline(label?: string) {
  return requestJSON<{ run: AdminEvalRun }>('/api/admin/eval/runs/offline', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ label: label ?? '' }),
  });
}

export function runAdminEvalLive(input: {
  mode: 'single' | 'batch';
  label?: string;
  enableJudge?: boolean;
  caseId?: number;
  caseType?: AdminEvalCaseType;
  title?: string;
  input?: AdminEvalCaseInput;
  expected?: AdminEvalCaseExpected;
  caseIds?: number[];
  filterCaseType?: AdminEvalCaseType;
}) {
  return requestJSON<{ run: AdminEvalRun }>('/api/admin/eval/runs/live', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
}

export function listAdminEvalRuns(runType?: AdminEvalRunType | '', limit = 20, signal?: AbortSignal) {
  const qs = new URLSearchParams();
  if (runType) qs.set('runType', runType);
  if (limit > 0) qs.set('limit', String(limit));
  const suffix = qs.toString();
  return requestJSON<{ items: AdminEvalRun[]; liveRunActive: boolean }>(
    `/api/admin/eval/runs${suffix ? `?${suffix}` : ''}`,
    { signal },
  );
}

export function getAdminEvalRun(runId: number, signal?: AbortSignal) {
  return requestJSON<{ run: AdminEvalRun }>(`/api/admin/eval/runs/${runId}`, { signal });
}

export function compareAdminEvalRuns(baseRunId: number, targetRunId: number, signal?: AbortSignal) {
  const qs = new URLSearchParams({ baseRunId: String(baseRunId), targetRunId: String(targetRunId) });
  return requestJSON<{ comparison: AdminEvalComparison }>(`/api/admin/eval/compare?${qs}`, { signal });
}
