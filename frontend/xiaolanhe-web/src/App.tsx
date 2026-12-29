import { FormEvent, KeyboardEvent, lazy, Suspense, useEffect, useMemo, useRef, useState } from 'react';
import AccountSettings from './components/AccountSettings';
import AuthCard from './components/AuthCard';
import AssistantDrawer, { CopilotContextHint } from './components/AssistantDrawer';
import CommercePage, { createCommerceIdempotencyKeys } from './components/CommercePage';
import CommunityPage from './components/CommunityPage';
import type { Channel } from './lib/api';
import PostComposerPage, { resumeGuestDraft } from './components/PostComposerPage';
import {
  GameCoverTile,
  IconArrowLeft,
  IconCompass,
  IconGamepad,
  IconLogOut,
  IconPenLine,
  IconSearch,
  IconSparkles,
  IconTrash,
  UserAvatar
} from './components/ui/primitives';
import {
  ChatAdmissionError,
  ChatFeedbackRating,
  ChatFeedbackReason,
  CitationItem,
  CommunityPost,
  Game,
  SearchProgressEvent,
  User,
  generateChatTitle,
  getGame,
  getMe,
  listCommunityPosts,
  listGames,
  login,
  logout,
  register,
  streamChatMessage,
  submitChatFeedback
} from './lib/api';
import {
  buildConversationTitle,
  ConversationRecord,
  createConversation,
  groupConversationsByDate,
  loadConversations,
  saveConversations
} from './lib/conversationStore';
import { generateUUID } from './lib/uuid';

const ChatMessageList = lazy(() => import('./components/ChatMessageList'));
import AdminGate from './components/AdminGate';
import AdminWorkspace from './components/AdminWorkspace';
import AdminOpsPanel from './components/AdminOpsPanel';
import AdminTools from './components/AdminTools';
import { adminPath, readAdminRoute, type AdminPage, type AdminRoute } from './lib/adminRoute';
const COMMERCE_UI_ENABLED = false;

const suggestedQuestions = [
  ['新手攻略', '我刚开始玩《游戏名》，前几小时应该做什么？'],
  ['版本怎么选', '《游戏名》的标准版和豪华版有什么区别？'],
  ['找同类游戏', '我喜欢《游戏名》，有哪些玩法相近的游戏？']
] as const;

type View = 'community' | 'create-post' | 'discover' | 'assistant' | 'commerce' | 'orders' | 'account';
type AuthMode = 'login' | 'register';
type ActiveStream = {
  controller: AbortController;
  conversationId: string;
  assistantMessageId: string;
};

function formatPrice(game: Game): string {
	const price = game.editions?.find((edition) => edition.price)?.price;
	return price ? `${price.currency} ${(price.amountMinor / 100).toFixed(2)}` : '暂未定价';
}

function SidebarToggleIcon({ collapsed }: { collapsed: boolean }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <rect x="3" y="4" width="18" height="16" rx="3" fill="none" stroke="currentColor" strokeWidth="1.8" />
      {collapsed ? (
        <path d="M10 7h1v10h-1z" fill="currentColor" />
      ) : (
        <path d="M13 7h1v10h-1z" fill="currentColor" />
      )}
    </svg>
  );
}

function NewChatIcon() {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <path
        d="M13.5 5.5 18.5 10.5M7 17l2.7-.5L18 8.2a1.8 1.8 0 0 0 0-2.5l-.7-.7a1.8 1.8 0 0 0-2.5 0L6.5 13.3 6 16z"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

export default function App() {
	const [view, setView] = useState<View>('community');
	const [user, setUser] = useState<User | null>(null);
	const [games, setGames] = useState<Game[]>([]);
	const [purchaseGames, setPurchaseGames] = useState<Game[]>([]);
	const [selectedGame, setSelectedGame] = useState<Game | null>(null);
	const [selectedGamePosts, setSelectedGamePosts] = useState<CommunityPost[]>([]);
	const [activeCommunityPost, setActiveCommunityPost] = useState<CommunityPost | null>(null);
	const [pendingCommunityPost, setPendingCommunityPost] = useState<CommunityPost | null>(null);
	const activeChannel = useRef<Channel | undefined>(undefined);
	const [composerChannel, setComposerChannel] = useState<Channel>();
	const resumeComposer = useRef(false);
	const [composerGameId, setComposerGameId] = useState('');
  const [admin, setAdmin] = useState(() => readAdminRoute(new URL(location.href)));
  const loginTarget = useRef<AdminRoute | null>(null);
  const accountMenu = useRef<HTMLDivElement>(null);
	const [drawerOpen, setDrawerOpen] = useState(false);
	const [editingCommunityPost, setEditingCommunityPost] = useState(false);
	const [renamingId, setRenamingId] = useState<string | null>(null);
	const [renamingValue, setRenamingValue] = useState('');
	const [catalogQuery, setCatalogQuery] = useState('');
	const [catalogLoading, setCatalogLoading] = useState(false);
	const [detailLoading, setDetailLoading] = useState(false);
	const [authMode, setAuthMode] = useState<AuthMode>('login');
	const [username, setUsername] = useState('');
	const [displayName, setDisplayName] = useState('');
	const [password, setPassword] = useState('');
	const [authBusy, setAuthBusy] = useState(false);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [conversations, setConversations] = useState<ConversationRecord[]>(() => {
    const existing = loadConversations();
    return existing.length > 0 ? existing : [createConversation()];
  });
  const [activeConversationId, setActiveConversationId] = useState<string>(() => conversations[0].id);
  const [input, setInput] = useState('');
  const [deepSearch, setDeepSearch] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const conversationStageRef = useRef<HTMLElement | null>(null);
  const composerRef = useRef<HTMLTextAreaElement | null>(null);
  const draftRevision = useRef(0);
  function editPrompt(value: string) {
    draftRevision.current++;
    setInput(value);
  }
	const activeStreamRef = useRef<ActiveStream | null>(null);
	const authStateVersionRef = useRef(0);
	const authRequestPendingRef = useRef<number | null>(null);
	const catalogRequestRef = useRef(0);
	const detailRequestRef = useRef(0);
  const commerceKeysRef = useRef(createCommerceIdempotencyKeys());
  const commerceKeysOwnerRef = useRef<User['id'] | null>(null);

  function enterAdmin(page: AdminPage, game = '') {
    accountMenu.current?.hidePopover?.();
    if (admin?.page === page && admin.game === game) return;
    authStateVersionRef.current++;
    const sourceGame = admin ? history.state?.sourceGame : game;
    if (!admin) history.replaceState({ sourceGame }, '', location.href);
    history.pushState({ sourceGame }, '', adminPath(page, game));
    setDrawerOpen(false);
    setEditingCommunityPost(false);
    setAdmin({ page, game });
  }

  function restoreFront() {
    const slug = history.state?.sourceGame;
    setAdmin(null);
    setDrawerOpen(false);
    setEditingCommunityPost(false);
    if (typeof slug === 'string' && slug) {
      navigate('discover');
      setSelectedGame(null);
      void openGame(slug);
    }
  }

  function exitAdmin() {
    restoreFront();
    history.replaceState(null, '', '/');
  }

  useEffect(() => {
    function syncHistory() {
      const route = readAdminRoute(new URL(location.href));
      loginTarget.current = null;
      setDrawerOpen(false);
      if (route) {
        authStateVersionRef.current++;
        detailRequestRef.current++;
        setDetailLoading(false);
        setAdmin(route);
      }
      else restoreFront();
    }
    window.addEventListener('popstate', syncHistory);
    return () => window.removeEventListener('popstate', syncHistory);
  }, []);

  function navigate(nextView: View) {
    accountMenu.current?.hidePopover?.();
    if (nextView !== 'account') loginTarget.current = null;
    if (history.state?.sourceGame) history.replaceState(null, '', '/');
    if (nextView !== 'account') resumeComposer.current = false;
    if (nextView !== 'community') {
      activeChannel.current = undefined;
      setEditingCommunityPost(false);
    }
    if (view === 'discover' && nextView !== 'discover') {
      detailRequestRef.current += 1;
      setDetailLoading(false);
    }
    if (nextView === 'assistant' || nextView === 'create-post') {
      setDrawerOpen(false);
    }
    setError(null);
    setView(nextView);
  }

  function openCreatePost(prefillGameId = '', channel?: Channel) {
    setComposerChannel(channel ?? (!prefillGameId && view === 'community' ? activeChannel.current : undefined));
    setComposerGameId(prefillGameId);
    navigate('create-post');
  }

  function askInDrawer(prompt: string) {
    setDrawerOpen(true);
    void submitMessage(prompt);
  }

  const copilotContextHint = useMemo<CopilotContextHint | null>(() => {
    if (view === 'discover' && selectedGame) {
      return {
        kind: 'game',
        title: selectedGame.name,
        suggestions: [
          { label: '新手攻略', prompt: `《${selectedGame.name}》新手前几小时应该怎么玩？` },
          { label: '版本怎么选', prompt: `《${selectedGame.name}》各个版本和价格有什么区别，怎么选划算？` },
          { label: '同类推荐', prompt: `喜欢《${selectedGame.name}》的话，有哪些玩法相近的高口碑游戏？` }
        ]
      };
    }
    if (view === 'community' && activeCommunityPost) {
      const gamePrefix = activeCommunityPost.game ? `（关联游戏：${activeCommunityPost.game.name}）` : '';
      return {
        kind: 'post',
        title: activeCommunityPost.title,
        suggestions: [
          {
            label: '总结要点',
            prompt: `帮我总结这篇社区帖子的核心要点${gamePrefix}：「${activeCommunityPost.title}」\n${activeCommunityPost.content.slice(0, 400)}`
          },
          {
            label: '联网核实',
            prompt: `请结合最新资料核实这篇帖子里的内容是否准确或有新版本变动${gamePrefix}：「${activeCommunityPost.title}」\n${activeCommunityPost.content.slice(0, 300)}`
          }
        ]
      };
    }
    return null;
  }, [view, selectedGame, activeCommunityPost]);

  const conversationGroups = useMemo(() => groupConversationsByDate(conversations), [conversations]);

  const activeConversation = useMemo(() => {
    return conversations.find((item) => item.id === activeConversationId) ?? conversations[0];
  }, [activeConversationId, conversations]);
  const hasMessages = !!activeConversation?.messages.length;
  const lastMessageContent = activeConversation?.messages[activeConversation.messages.length - 1]?.content ?? '';

  const canSubmit = useMemo(() => input.trim().length > 0 && !loading, [input, loading]);

  useEffect(() => {
    saveConversations(conversations, user?.id);
  }, [conversations, user?.id]);

  useEffect(() => {
    const userId = user?.id ?? null;
    if (commerceKeysOwnerRef.current === userId) return;
    commerceKeysOwnerRef.current = userId;
    commerceKeysRef.current.claims.clear();
    commerceKeysRef.current.orders.clear();
    commerceKeysRef.current.payments.clear();
    commerceKeysRef.current.flashSales.clear();
  }, [user?.id]);

	useEffect(() => {
		const authStateVersion = authStateVersionRef.current;
		if (!admin) void getMe().then((nextUser) => {
			if (authStateVersion !== authStateVersionRef.current) return;
			setUser(nextUser);
			if (nextUser) switchConversationOwner(nextUser.id);
		}).catch((requestError) => {
			if (authStateVersion === authStateVersionRef.current) {
				setError(requestError instanceof Error ? requestError.message : '账号状态加载失败');
			}
		});
		void loadCatalog('');
		return () => activeStreamRef.current?.controller.abort();
	}, []);

  useEffect(() => {
    if (!activeConversation && conversations.length > 0) {
      setActiveConversationId(conversations[0].id);
    }
  }, [activeConversation, conversations]);

	useEffect(() => {
		if (!COMMERCE_UI_ENABLED || (view !== 'commerce' && view !== 'orders')) return;
		let active = true;
		setPurchaseGames([]);
		setError(null);
		// ponytail: bounded by the 50-item catalog page; add a batch offers endpoint when this becomes measurable.
		void Promise.all(games.map((game) => game.editions ? game : getGame(game.slug))).then((details) => {
			if (active) setPurchaseGames(details);
		}).catch((requestError) => {
			if (active) setError(requestError instanceof Error ? requestError.message : '购买信息加载失败');
		});
		return () => { active = false; };
	}, [games, view]);

  useEffect(() => {
    const container = conversationStageRef.current;
    if (!container) {
      return;
    }

    const frame = window.requestAnimationFrame(() => {
      container.scrollTo({
        top: container.scrollHeight,
        behavior: 'auto'
      });
    });

    return () => window.cancelAnimationFrame(frame);
  }, [
    activeConversationId,
    activeConversation?.messages.length,
    lastMessageContent,
    loading,
    view
  ]);

  function handleNewChat(stayInDrawer = false) {
		cancelActiveStream();
		if (!stayInDrawer) {
			navigate('assistant');
		}
    const draft = conversations.find((conversation) => conversation.messages.length === 0);
    const next = draft ?? createConversation();
    if (!draft) setConversations((current) => [next, ...current]);
    setActiveConversationId(next.id);
    setInput('');
    setError(null);
    setLoading(false);
  }

  function startRenameConversation(conversation: ConversationRecord) {
    setRenamingId(conversation.id);
    setRenamingValue(conversation.title);
  }

  function commitRenameConversation(conversationId: string) {
    const trimmed = renamingValue.trim();
    setRenamingId(null);
    if (!trimmed) return;
    setConversations((current) =>
      current.map((item) =>
        item.id === conversationId ? { ...item, title: trimmed.slice(0, 32), customTitle: true } : item
      )
    );
  }

  function deleteConversationById(conversationId: string) {
    if (activeStreamRef.current?.conversationId === conversationId) {
      cancelActiveStream();
    }
    setConversations((current) => {
      const remaining = current.filter((item) => item.id !== conversationId);
      if (remaining.length === 0) {
        const fresh = createConversation();
        setActiveConversationId(fresh.id);
        return [fresh];
      }
      if (activeConversationId === conversationId) {
        setActiveConversationId(remaining[0].id);
      }
      return remaining;
    });
    if (renamingId === conversationId) {
      setRenamingId(null);
    }
  }

  function switchConversationOwner(userId?: string) {
		cancelActiveStream();
    const existing = loadConversations(userId);
    const next = existing.length > 0 ? existing : [createConversation()];
    setConversations(next);
    setActiveConversationId(next[0].id);
    setInput('');
    setError(null);
    setLoading(false);
  }

  function cancelActiveStream() {
    const stream = activeStreamRef.current;
    activeStreamRef.current = null;
    stream?.controller.abort();
    if (stream) {
      setConversations((current) =>
        current.map((conversation) =>
          conversation.id === stream.conversationId
            ? {
                ...conversation,
                messages: conversation.messages.map((message) =>
                  message.id === stream.assistantMessageId && message.content === ''
                    ? { ...message, content: '已停止生成。' }
                    : message
                )
              }
            : conversation
        )
      );
    }
    setLoading(false);
  }

  function selectConversation(conversationId: string) {
    cancelActiveStream();
    if (conversationId === activeConversation?.id) {
      return;
    }
    setActiveConversationId(conversationId);
    setInput('');
    setError(null);
  }

  async function submitMessage(promptOverride?: string) {
    const content = (promptOverride ?? input).trim();
    if (!content || loading || !activeConversation) {
      return;
    }

    const localConversationId = activeConversation.id;
    const isFirstTurn = activeConversation.messages.length === 0;
    const userMessageId = generateUUID();
    const assistantId = generateUUID();
    const revision = draftRevision.current;
    const draft = input || content;
    const title =
      isFirstTurn && !activeConversation.customTitle ? buildConversationTitle(content) : activeConversation.title;
    const now = new Date().toISOString();
    const resolvedSessionId = activeConversation.sessionId ?? localConversationId;
    let accumulatedAnswer = '';

    setConversations((current) =>
      current.map((conversation) =>
        conversation.id === localConversationId
          ? {
              ...conversation,
              title,
              sessionId: resolvedSessionId,
              updatedAt: now,
              messages: [
                ...conversation.messages,
                {
                  id: userMessageId,
                  role: 'user',
                  content
                },
                {
                  id: assistantId,
                  role: 'assistant',
                  content: '',
                  ...(deepSearch ? { deepSearch: true } : {})
                }
              ]
            }
          : conversation
      )
    );

    setInput('');
    setError(null);
    setLoading(true);
		const controller = new AbortController();
		activeStreamRef.current = { controller, conversationId: localConversationId, assistantMessageId: assistantId };

    const upsertProgressStep = (steps: SearchProgressEvent[] | undefined, nextStep: SearchProgressEvent): SearchProgressEvent[] => {
      const list = steps ? [...steps] : [];
      if (nextStep.stepId) {
        const idx = list.findIndex((item) => item.stepId === nextStep.stepId);
        if (idx >= 0) {
          list[idx] = nextStep;
          return list;
        }
      }
      list.push(nextStep);
      return list;
    };

    try {
      const requestPayload = deepSearch
        ? { sessionId: resolvedSessionId, message: content, deepSearch: true }
        : { sessionId: resolvedSessionId, message: content };
      const result = await streamChatMessage(
        requestPayload,
        (chunk) => {
          if (controller.signal.aborted || activeStreamRef.current?.controller !== controller) {
            return;
          }
          accumulatedAnswer += chunk;
          setConversations((current) =>
            current.map((conversation) =>
              conversation.id === localConversationId
                ? {
                    ...conversation,
                    updatedAt: new Date().toISOString(),
                    messages: conversation.messages.map((message) =>
                      message.id === assistantId
                        ? { ...message, content: message.content + chunk }
                        : message
                    )
                  }
                : conversation
            )
          );
        },
        controller.signal,
        {
          onProgress: (progressEvent: SearchProgressEvent) => {
            if (controller.signal.aborted || activeStreamRef.current?.controller !== controller) {
              return;
            }
            setConversations((current) =>
              current.map((conversation) =>
                conversation.id === localConversationId
                  ? {
                      ...conversation,
                      updatedAt: new Date().toISOString(),
                      messages: conversation.messages.map((message) =>
                        message.id === assistantId
                          ? { ...message, progress: upsertProgressStep(message.progress, progressEvent) }
                          : message
                      )
                    }
                  : conversation
              )
            );
          },
          onCitations: (citations: CitationItem[]) => {
            if (controller.signal.aborted || activeStreamRef.current?.controller !== controller) {
              return;
            }
            setConversations((current) =>
              current.map((conversation) =>
                conversation.id === localConversationId
                  ? {
                      ...conversation,
                      updatedAt: new Date().toISOString(),
                      messages: conversation.messages.map((message) =>
                        message.id === assistantId
                          ? { ...message, citations }
                          : message
                      )
                    }
                  : conversation
              )
            );
          }
        }
      );
      const canonicalConversationId = result?.conversationId?.trim();
      const effectiveSessionId = canonicalConversationId || resolvedSessionId;
      if (canonicalConversationId && !controller.signal.aborted && activeStreamRef.current?.controller === controller) {
        setConversations((current) =>
          current.map((conversation) =>
            conversation.id === localConversationId
              ? { ...conversation, sessionId: canonicalConversationId }
              : conversation
          )
        );
      }
      if (isFirstTurn && !controller.signal.aborted) {
        void generateChatTitle({
          sessionId: effectiveSessionId,
          message: content,
          answer: accumulatedAnswer.slice(0, 260)
        })
          .then((smartTitle) => {
            if (!smartTitle) return;
            setConversations((current) =>
              current.map((conversation) =>
                conversation.id === localConversationId && !conversation.customTitle
                  ? { ...conversation, title: smartTitle }
                  : conversation
              )
            );
          })
          .catch(() => {
            // Keep Stage 1 cleaned title silently when auto-title service is unavailable.
          });
      }
    } catch (requestError) {
		if (controller.signal.aborted || (requestError instanceof DOMException && requestError.name === 'AbortError')) {
			return;
		}
      if (activeStreamRef.current?.controller !== controller) {
        return;
      }
      if (requestError instanceof ChatAdmissionError) {
        // Admission failed before SSE and before the server persisted this turn.
        setConversations((current) => current.map((conversation) =>
          conversation.id === localConversationId
            ? {
                ...conversation,
                title: conversation.customTitle || conversation.title !== title ? conversation.title : activeConversation.title,
                sessionId: activeConversation.sessionId,
                updatedAt: activeConversation.updatedAt,
                messages: conversation.messages.filter(({ id }) => id !== userMessageId && id !== assistantId)
              }
            : conversation
        ));
        setError(requestError.message);
        if (draftRevision.current === revision) {
          setInput(draft);
          const composer = composerRef.current;
          // React may have reused the focused send button as the stop button.
          if (document.activeElement === document.body || document.activeElement === composer?.form?.querySelector('.composer-send')) {
            composer?.focus();
          }
        }
        return;
      }
      const message = requestError instanceof Error ? requestError.message : '请求失败';
      setError(message);
      setConversations((current) =>
        current.map((conversation) =>
          conversation.id === localConversationId
            ? {
                ...conversation,
                messages: conversation.messages.map((message) =>
                  message.id === assistantId && message.content === ''
                    ? { ...message, content: '生成失败，请重试。' }
                    : message
                )
              }
            : conversation
        )
      );
    } finally {
      if (activeStreamRef.current?.controller === controller) {
        activeStreamRef.current = null;
        setLoading(false);
      }
    }
  }

	async function loadCatalog(query: string) {
		detailRequestRef.current += 1;
		setDetailLoading(false);
		const request = ++catalogRequestRef.current;
		setCatalogLoading(true);
		setError(null);
		try {
			const nextGames = await listGames(query);
			if (request !== catalogRequestRef.current) return;
			setGames(nextGames);
		} catch (requestError) {
			if (request === catalogRequestRef.current) {
				setError(requestError instanceof Error ? requestError.message : '游戏目录加载失败');
			}
		} finally {
			if (request === catalogRequestRef.current) setCatalogLoading(false);
		}
	}

	async function openGame(slug: string) {
		const request = ++detailRequestRef.current;
		setDetailLoading(true);
		setSelectedGamePosts([]);
		try {
			const game = await getGame(slug);
			if (request !== detailRequestRef.current) return;
			setSelectedGame(game);
			void listCommunityPosts(game.id)
				.then((page) => {
					if (request === detailRequestRef.current) {
						setSelectedGamePosts(page.items.slice(0, 5));
					}
				})
				.catch(() => {
					// Related posts are best-effort inside game detail.
				});
		} catch (requestError) {
			if (request === detailRequestRef.current) {
				setError(requestError instanceof Error ? requestError.message : '游戏详情加载失败');
			}
		} finally {
			if (request === detailRequestRef.current) setDetailLoading(false);
		}
	}

	async function submitAuth(event: FormEvent<HTMLFormElement>) {
		event.preventDefault();
		if (authRequestPendingRef.current !== null) return;
		const authStateVersion = ++authStateVersionRef.current;
		authRequestPendingRef.current = authStateVersion;
		setAuthBusy(true);
		setError(null);
		try {
			const nextUser = authMode === 'login' ? await login(username, password) : await register(username, displayName, password);
			if (authStateVersion !== authStateVersionRef.current) return;
			setUser(nextUser);
			switchConversationOwner(nextUser.id);
			setPassword('');
            const target = loginTarget.current;
            loginTarget.current = null;
            if (target && nextUser.role === 'admin') enterAdmin(target.page, target.game);
            else if (target) navigate('community');
            else if (resumeComposer.current) {
                resumeGuestDraft(nextUser.id);
                navigate('create-post');
            } else navigate('assistant');
		} catch (requestError) {
			if (authStateVersion === authStateVersionRef.current) {
				setError(requestError instanceof Error ? requestError.message : '认证失败');
			}
		} finally {
			if (authRequestPendingRef.current === authStateVersion) {
				authRequestPendingRef.current = null;
				setAuthBusy(false);
			}
		}
	}

	async function signOut() {
		if (authRequestPendingRef.current !== null) return;
		const authStateVersion = ++authStateVersionRef.current;
		authRequestPendingRef.current = authStateVersion;
		setAuthBusy(true);
		setError(null);
		try {
			await logout();
			if (authStateVersion !== authStateVersionRef.current) return;
			setUser(null);
			switchConversationOwner();
			navigate('assistant');
		} catch (requestError) {
			if (authStateVersion === authStateVersionRef.current) {
				setError(requestError instanceof Error ? requestError.message : '退出登录失败');
			}
		} finally {
			if (authRequestPendingRef.current === authStateVersion) {
				authRequestPendingRef.current = null;
				setAuthBusy(false);
			}
		}
	}

  function handleMessageFeedback(messageId: string, rating: ChatFeedbackRating, reason?: ChatFeedbackReason) {
    const convId = activeConversation?.id;
    const sessionId = activeConversation?.sessionId;
    if (!convId) return;
    setConversations((current) =>
      current.map((conversation) =>
        conversation.id === convId
          ? {
              ...conversation,
              messages: conversation.messages.map((message) =>
                message.id === messageId
                  ? {
                      ...message,
                      feedback: rating === 'none' ? undefined : { rating, ...(reason ? { reason } : {}) }
                    }
                  : message
              )
            }
          : conversation
      )
    );
    void submitChatFeedback({ sessionId, messageId, rating, reason }).catch(() => {
      // Keep local feedback state even if telemetry endpoint is transiently unreachable.
    });
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    await submitMessage();
  }

  async function handleComposerKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing && event.keyCode !== 229) {
      event.preventDefault();
      await submitMessage();
    }
  }

  const assistantDrawer = (
    <AssistantDrawer
      open={drawerOpen}
      conversation={activeConversation}
      input={input}
      inputRef={composerRef}
      deepSearch={deepSearch}
      loading={loading}
      error={error}
      contextHint={admin ? null : copilotContextHint}
      onOpen={() => setDrawerOpen(true)}
      onClose={() => setDrawerOpen(false)}
      onExpandFullScreen={() => { if (admin) exitAdmin(); navigate('assistant'); }}
      onNewChat={() => handleNewChat(true)}
      onInputChange={editPrompt}
      onToggleDeepSearch={() => setDeepSearch((current) => !current)}
      onSubmit={(override) => void submitMessage(override)}
      onStop={cancelActiveStream}
      onFeedback={handleMessageFeedback}
    />
  );

  if (admin) {
    return (
      <AdminGate
        key={admin.page + '/' + admin.game}
        onIdentity={identity => {
          authStateVersionRef.current++;
          if (user?.id !== identity?.id || user?.role !== identity?.role) {
            setDrawerOpen(false);
            switchConversationOwner(identity?.id);
          }
          setUser(identity);
        }}
        onExit={exitAdmin}
        onLogin={() => {
          loginTarget.current = admin.page === 'unknown' ? null : admin;
          history.replaceState(null, '', '/');
          setAdmin(null);
          setAuthMode('login');
          navigate('account');
        }}
      >
        {identity => (
          <AdminWorkspace
            key={identity.id}
            page={admin.page}
            name={identity.displayName}
            homeOverview={admin.page === 'home' ? <AdminOpsPanel /> : undefined}
            onNavigate={page => enterAdmin(page)}
            onExit={exitAdmin}
            onSignOut={() => {
              history.replaceState(null, '', '/');
              setAdmin(null);
              setUser(null);
              setDrawerOpen(false);
              switchConversationOwner();
              navigate('community');
              void signOut();
            }}
          >
            <AdminTools {...admin} onAskAssistant={askInDrawer} />
            {admin.page === 'graph' && drawerOpen && assistantDrawer}
          </AdminWorkspace>
        )}
      </AdminGate>
    );
  }

  const showSiteFooter =
    (view === 'community' && !editingCommunityPost) || view === 'discover' || view === 'account';

  return (
    <div className={`gpt-shell ${view === 'assistant' ? 'assistant-view' : ''} ${sidebarCollapsed ? 'sidebar-collapsed' : ''} ${showSiteFooter ? 'has-site-footer' : ''}`}>
      <header className="topbar">
        <div className="topbar-inner">
          <button className="portal-brand" type="button" aria-label="小蓝盒首页" onClick={() => navigate('community')}>
            <span className="portal-mark" aria-hidden="true" />
            <span>小蓝盒</span>
          </button>
          <nav className="primary-navigation" aria-label="主要导航">
            <button className={`nav-item ${view === 'community' || view === 'create-post' ? 'active' : ''}`} aria-current={view === 'community' ? "page" : undefined} type="button" aria-label="社区" onClick={() => navigate('community')}>
              <span className="nav-icon"><IconCompass /></span><span className="nav-label">社区</span>
            </button>
            <button className={`nav-item ${view === 'discover' ? 'active' : ''}`} aria-current={view === 'discover' ? "page" : undefined} type="button" aria-label="游戏库" onClick={() => navigate('discover')}>
              <span className="nav-icon"><IconGamepad /></span><span className="nav-label">游戏库</span>
            </button>

            {COMMERCE_UI_ENABLED ? (
              <button className={`nav-item ${view === 'commerce' ? 'active' : ''}`} aria-current={view === 'commerce' ? "page" : undefined} type="button" aria-label="优惠商店" onClick={() => navigate('commerce')}>
                <span className="nav-icon">%</span><span className="nav-label">优惠商店</span>
              </button>
            ) : null}
            <button className={`nav-item primary ${view === 'assistant' ? 'active' : ''}`} aria-current={view === 'assistant' ? "page" : undefined} type="button" aria-label="游戏助手" onClick={() => navigate('assistant')}>
              <span className="nav-icon"><IconSparkles /></span><span className="nav-label">游戏助手</span>
            </button>
            {COMMERCE_UI_ENABLED ? (
              <button className={`nav-item ${view === 'orders' ? 'active' : ''}`} aria-current={view === 'orders' ? "page" : undefined} type="button" aria-label="我的订单" onClick={() => navigate('orders')}>
                <span className="nav-icon">▤</span><span className="nav-label">我的订单</span>
              </button>
            ) : null}
          </nav>
          <div className="topbar-actions">
            <button className="topbar-create-btn" type="button" aria-label="发布帖子" onClick={() => openCreatePost()}>
              <IconPenLine />
              <span>发帖</span>
            </button>
            <button className={`account-entry ${view === 'account' ? 'active' : ''}`} type="button"
              popoverTarget={user?.role === 'admin' ? 'account-menu' : undefined}
              onClick={event => {
                if (user?.role !== 'admin') return navigate('account');
                const rect = event.currentTarget.getBoundingClientRect();
                if (accountMenu.current) {
                  accountMenu.current.style.top = rect.bottom + 6 + 'px';
                  accountMenu.current.style.right = Math.max(8, innerWidth - rect.right) + 'px';
                }
              }}>
              {user ? <UserAvatar name={user.displayName} size="sm" /> : null}
              <span>{user?.displayName ?? '登录 / 注册'}</span>
            </button>
            {user?.role === 'admin' && (
              <div id="account-menu" ref={accountMenu} popover="auto">
                <button type="button" onClick={() => navigate('account')}>个人中心</button>
                <button type="button" onClick={() => enterAdmin('home')}>管理后台</button>
              </div>
            )}
            {user && view !== 'account' ? (
              <button className="signout-entry" type="button" title="退出登录" aria-label="退出登录" disabled={authBusy} onClick={() => void signOut()}>
                <IconLogOut />
              </button>
            ) : null}
          </div>
        </div>
      </header>

      {view === 'assistant' && !sidebarCollapsed ? (
        <aside className="sidebar" aria-label="对话">
          <div className="sidebar-top">
            <div className="brand-row">
              <button className="sidebar-new-chat" type="button" aria-label="新建对话" onClick={() => handleNewChat()}>
                <NewChatIcon />
                <span>新建对话</span>
              </button>
              <button className="collapse-button" type="button" aria-label="收起侧边栏" aria-expanded={true} onClick={() => setSidebarCollapsed(true)}>
                <SidebarToggleIcon collapsed={false} />
              </button>
            </div>
            <section className="history-panel">
              <div className="history-list">
                {conversationGroups.map((group) => (
                  <div className="history-group" key={group.label}>
                    <div className="history-title">{group.label}</div>
                    {group.items.map((conversation) => {
                      const isActive = conversation.id === activeConversation?.id;
                      const isRenaming = renamingId === conversation.id;
                      return (
                        <div key={conversation.id} className={`history-row ${isActive ? 'active' : ''}`}>
                          {isRenaming ? (
                            <form
                              className="history-rename-form"
                              onSubmit={(event) => {
                                event.preventDefault();
                                commitRenameConversation(conversation.id);
                              }}
                            >
                              <input
                                autoFocus
                                aria-label="重命名对话"
                                value={renamingValue}
                                maxLength={32}
                                onChange={(event) => setRenamingValue(event.target.value)}
                                onBlur={() => commitRenameConversation(conversation.id)}
                                onKeyDown={(event) => {
                                  if (event.key === 'Escape') setRenamingId(null);
                                }}
                              />
                            </form>
                          ) : (
                            <>
                              <button
                                type="button"
                                className={`history-item ${isActive ? 'active' : ''}`}
                                aria-current={isActive ? true : undefined}
                                onClick={() => selectConversation(conversation.id)}
                              >
                                <span className="history-item-title">{conversation.title}</span>
                              </button>
                              <div className="history-item-actions">
                                <button
                                  type="button"
                                  className="history-action-btn"
                                  title="重命名"
                                  aria-label={`重命名 ${conversation.title}`}
                                  onClick={() => startRenameConversation(conversation)}
                                >
                                  <IconPenLine />
                                </button>
                                <button
                                  type="button"
                                  className="history-action-btn danger"
                                  title="删除对话"
                                  aria-label={`删除 ${conversation.title}`}
                                  onClick={() => deleteConversationById(conversation.id)}
                                >
                                  <IconTrash />
                                </button>
                              </div>
                            </>
                          )}
                        </div>
                      );
                    })}
                  </div>
                ))}
              </div>
            </section>
          </div>
        </aside>
      ) : null}

      <main className={`main-stage ${view === 'assistant' && !hasMessages ? 'chat-empty' : ''}`}>
        {view === 'assistant' ? (
          <>
            {sidebarCollapsed ? (
              <div className="sidebar-floating-controls">
                <button className="collapse-button" type="button" aria-label="展开侧边栏" aria-expanded={false} onClick={() => setSidebarCollapsed(false)}>
                  <SidebarToggleIcon collapsed={true} />
                </button>
                <button className="collapse-button" type="button" aria-label="新建对话" title="新建对话" onClick={() => handleNewChat()}>
                  <NewChatIcon />
                </button>
              </div>
            ) : null}
            {hasMessages && activeConversation ? (
              <section className="conversation-stage" aria-label="聊天消息" ref={conversationStageRef}>
                <Suspense fallback={<div className="message-render-loading" role="status">正在加载对话…</div>}>
                  <ChatMessageList messages={activeConversation.messages} loading={loading} onFeedback={handleMessageFeedback} />
                </Suspense>
              </section>
            ) : null}
            <section className="composer-shell" aria-label="提问">
              {!hasMessages ? (
                <div className="welcome-block">
                  <span className="portal-mark" aria-hidden="true" />
                  <h1>今天想聊哪款游戏？</h1>
                  <p>查攻略、比较版本，或者找下一款想玩的游戏。</p>
                </div>
              ) : null}
              <form className="composer-card" onSubmit={handleSubmit}>
                <textarea ref={composerRef} aria-label="向游戏助手提问" value={input} onChange={(event) => editPrompt(event.target.value)} onKeyDown={handleComposerKeyDown} placeholder={deepSearch ? '输入复杂攻略、隐藏支线或多源对比问题，开启多轮深度检索…' : '问攻略、版本或社区内容'} rows={2} />
                <div className="composer-actions-bar">
                  <button
                    type="button"
                    className={`deep-search-toggle ${deepSearch ? 'active' : ''}`}
                    aria-pressed={deepSearch}
                    onClick={() => setDeepSearch((current) => !current)}
                  >
                    <span className="deep-search-icon" aria-hidden="true">✦</span>
                    <span>深度搜索</span>
                  </button>
                  {loading ? <button className="composer-send" type="button" onClick={cancelActiveStream}>停止</button> : <button className="composer-send" type="submit" disabled={!canSubmit}>发送</button>}
                </div>
              </form>
              {!hasMessages ? (
                <div className="chat-suggestions" aria-label="示例问题">
                  {suggestedQuestions.map(([label, question]) => (
                    <button key={label} type="button" onClick={() => { editPrompt(question); composerRef.current?.focus(); }}>{label}</button>
                  ))}
                </div>
              ) : null}
              {error ? <div className="error-banner" role="alert">请求失败：{error}</div> : null}
            </section>
          </>
        ) : null}

        {view === 'discover' ? (
          <section className="page-stage discovery-stage">
            <div className="xlh-container">
              {!selectedGame ? (
                <header className="xlh-library-header">
                  <div>
                    <h1>游戏库</h1>
                    <p>浏览收录游戏目录、查看版本定价与玩家社区讨论</p>
                  </div>
                  <form className="xlh-library-search" onSubmit={(event) => { event.preventDefault(); void loadCatalog(catalogQuery); }}>
                    <label htmlFor="catalog-query" className="sr-only">搜索游戏</label>
                    <IconSearch />
                    <input id="catalog-query" type="search" aria-label="搜索游戏" value={catalogQuery} onChange={(event) => setCatalogQuery(event.target.value)} placeholder="搜索游戏名称或关键词…" />
                    <button type="submit">搜索</button>
                  </form>
                </header>
              ) : null}
              {error ? <div className="error-banner" role="alert">{error}</div> : null}
              {selectedGame ? (
                <article className="xlh-game-detail-grid">
                  <div className="xlh-game-detail-main">
                    <button className="xlh-back-link" type="button" onClick={() => { setSelectedGame(null); setSelectedGamePosts([]); }}>
                      <IconArrowLeft />
                      <span>返回游戏库</span>
                    </button>
                    <div className="xlh-game-hero-card">
                      <GameCoverTile name={selectedGame.name} coverUrl={selectedGame.coverUrl} size="banner" />
                      <div className="xlh-game-hero-body">
                        <div className="xlh-game-hero-head">
                          <div>
                            <h1>{selectedGame.name}</h1>
                            <p className="game-detail-meta">{selectedGame.developer || '未知开发商'} · {selectedGame.releaseDate || '发售日期待定'}</p>
                          </div>
                          <div className="game-detail-actions">
                            <button type="button" className="copilot-inline-btn" onClick={() => askInDrawer(`请介绍一下《${selectedGame.name}》的核心玩法、亮点和版本区别`)}>
                              <IconSparkles />
                              <span>问小蓝盒这款游戏</span>
                            </button>
                            <button type="button" className="secondary-btn" onClick={() => openCreatePost(selectedGame.id)}>
                              <IconPenLine />
                              <span>发帖讨论</span>
                            </button>
                            {user?.role === 'admin' ? (
                              <button
                                type="button"
                                className="secondary-btn"
                                onClick={() => {
                                  enterAdmin('graph', selectedGame.slug);
                                }}
                              >
                                <span>查看图谱</span>
                              </button>
                            ) : null}
                          </div>
                        </div>
                        <p className="game-detail-summary">{selectedGame.description || selectedGame.summary}</p>
                      </div>
                    </div>

                    <section className="xlh-editions-section" aria-label="版本与参考定价">
                      <h2>版本与参考价格</h2>
                      <div className="edition-list">
                        {selectedGame.editions?.map((edition) => (
                          <div key={edition.id} className="xlh-edition-row">
                            <strong>{edition.name}</strong>
                            <span className="xlh-tabular-price">
                              {edition.price ? `${edition.price.currency} ${(edition.price.amountMinor / 100).toFixed(2)}` : '暂未定价'}
                            </span>
                          </div>
                        ))}
                      </div>
                    </section>
                  </div>

                  <aside className="xlh-game-detail-rail" aria-label="相关社区讨论">
                    <div className="xlh-rail-card">
                      <div className="xlh-rail-card-head">
                        <h2>相关社区讨论</h2>
                        <button type="button" className="xlh-rail-more" onClick={() => openCreatePost(selectedGame.id)}>去发帖 →</button>
                      </div>
                      {selectedGamePosts.length === 0 ? (
                        <p className="empty-state compact">这款游戏还没有玩家帖子，欢迎抢先分享体验。</p>
                      ) : (
                        <div className="game-related-list">
                          {selectedGamePosts.map((post) => (
                            <button
                              key={post.id}
                              type="button"
                              className="game-related-post-item"
                              onClick={() => {
                                setPendingCommunityPost(post);
                                navigate('community');
                              }}
                            >
                              <strong>{post.title}</strong>
                              <span>{post.author.displayName} · 评论 {post.commentCount} · 赞 {post.reactionCounts.like ?? 0}</span>
                            </button>
                          ))}
                        </div>
                      )}
                    </div>
                  </aside>
                </article>
              ) : catalogLoading || detailLoading ? <p className="empty-state">正在加载游戏目录…</p> : games.length === 0 ? <p className="empty-state">没有找到游戏。</p> : (
                <div className="xlh-game-grid">
                  {games.map((game) => (
                    <button className="xlh-library-card" type="button" key={game.id} onClick={() => void openGame(game.slug)}>
                      <GameCoverTile name={game.name} coverUrl={game.coverUrl} size="banner" />
                      <div className="xlh-library-card-body">
                        <strong>{game.name}</strong>
                        <p>{game.summary || '查看游戏版本价格与玩家讨论'}</p>
                        <div className="xlh-library-card-foot">
                          <span>{game.developer || '收录游戏'}</span>
                          <small className="xlh-tabular-price">{game.owned ? '已拥有' : formatPrice(game)}</small>
                        </div>
                      </div>
                    </button>
                  ))}
                </div>
              )}
            </div>
          </section>
        ) : null}



        {view === 'community' ? (
          <CommunityPage
            user={user}
            games={games}
            initialPost={pendingCommunityPost}
            onInitialPostConsumed={() => setPendingCommunityPost(null)}
            onRequireLogin={() => navigate('account')}
            onCreatePost={channel => openCreatePost('', channel)}
            onChannelChange={channel => { activeChannel.current = channel; }}
            onActivePostChange={setActiveCommunityPost}
            onEditingChange={(editing) => {
              setEditingCommunityPost(editing);
              if (editing) setDrawerOpen(false);
            }}
            onAskAssistant={askInDrawer}
          />
        ) : null}

        {view === 'create-post' ? (
          <PostComposerPage
            user={user}
            games={games}
            initialGameId={composerGameId}
            initialChannel={composerChannel}
            onRequireLogin={() => { resumeComposer.current = true; navigate('account'); }}
            onCancel={() => navigate('community')}
            onPublished={(created) => {
              setPendingCommunityPost(created);
              navigate('community');
            }}
          />
        ) : null}

		{COMMERCE_UI_ENABLED && (view === 'commerce' || view === 'orders') ? <section className="page-stage commerce-route-stage">{error ? <div className="error-banner" role="alert">{error}</div> : null}<CommercePage initialTab={view === 'orders' ? 'orders' : 'deals'} user={user} games={purchaseGames} idempotencyKeys={commerceKeysRef.current} onRequireLogin={() => navigate('account')} onOwned={() => void loadCatalog(catalogQuery)} onTabChange={(tab) => setView(tab === 'orders' ? 'orders' : 'commerce')} /></section> : null}

        {view === 'account' ? (
          <section className="page-stage auth-stage">
            {user ? (
              <AccountSettings
                user={user}
                authBusy={authBusy}
                onSignOut={() => void signOut()}
                onUserUpdated={(updated) => setUser(updated)}
              />
            ) : (
              <AuthCard
                authMode={authMode}
                authBusy={authBusy}
                username={username}
                displayName={displayName}
                password={password}
                error={error}
                onUsernameChange={setUsername}
                onDisplayNameChange={setDisplayName}
                onPasswordChange={setPassword}
                onToggleMode={() => setAuthMode(authMode === 'login' ? 'register' : 'login')}
                onSubmit={submitAuth}
              />
            )}
          </section>
        ) : null}

        {showSiteFooter ? (
          <footer className="site-icp-footer" aria-label="网站备案信息">
            <a
              className="site-icp-link"
              href="https://beian.miit.gov.cn/"
              target="_blank"
              rel="noopener noreferrer"
            >
              皖ICP备2026048849号-1
            </a>
          </footer>
        ) : null}
      </main>

      {view !== 'assistant' && view !== 'create-post' && !editingCommunityPost ? (
        assistantDrawer
      ) : null}
    </div>
  );
}
