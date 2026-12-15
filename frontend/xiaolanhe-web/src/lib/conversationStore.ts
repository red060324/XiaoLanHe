import type { ChatFeedbackRating, ChatFeedbackReason, CitationItem, SearchProgressEvent } from './api';
import { generateUUID } from './uuid';

export type MessageFeedback = {
  rating: ChatFeedbackRating;
  reason?: ChatFeedbackReason;
};

export type ConversationMessage = {
  id: string;
  role: 'user' | 'assistant';
  content: string;
  deepSearch?: boolean;
  citations?: CitationItem[];
  progress?: SearchProgressEvent[];
  feedback?: MessageFeedback;
};

export type ConversationRecord = {
  id: string;
  title: string;
  customTitle?: boolean;
  sessionId?: string;
  messages: ConversationMessage[];
  createdAt: string;
  updatedAt: string;
};

const STORAGE_KEY = 'xiaolanhe_local_conversations';

function storageKey(userId?: string): string {
  return `${STORAGE_KEY}:${userId ? `user:${userId}` : 'guest'}`;
}

export function loadConversations(userId?: string): ConversationRecord[] {
  try {
    const raw = localStorage.getItem(storageKey(userId));
    if (!raw) {
      return [];
    }
    const parsed = JSON.parse(raw) as ConversationRecord[];
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

export function saveConversations(records: ConversationRecord[], userId?: string): void {
  localStorage.setItem(storageKey(userId), JSON.stringify(records));
}

export function createConversation(): ConversationRecord {
  const now = new Date().toISOString();
  return {
    id: generateUUID(),
    title: '新对话',
    messages: [],
    createdAt: now,
    updatedAt: now
  };
}

const TITLE_FILLER_PREFIXES = [
  '请问一下',
  '请问',
  '帮我看看',
  '帮我查一下',
  '帮我',
  '我想问一下',
  '我想问',
  '能告诉我',
  '可以介绍一下'
];

export function buildConversationTitle(firstUserMessage: string): string {
  let normalized = firstUserMessage.trim().replace(/\s+/g, ' ');
  for (const prefix of TITLE_FILLER_PREFIXES) {
    if (normalized.startsWith(prefix)) {
      const stripped = normalized.slice(prefix.length).trim();
      if (stripped.length > 0) {
        normalized = stripped;
        break;
      }
    }
  }
  normalized = normalized.replace(/[？?！!。.\s]+$/g, '');
  if (!normalized) {
    return '新对话';
  }
  return normalized.length > 18 ? `${normalized.slice(0, 18)}…` : normalized;
}

export type ConversationDateGroup = {
  label: '今天' | '昨天' | '更早';
  items: ConversationRecord[];
};

export function groupConversationsByDate(records: ConversationRecord[], now = new Date()): ConversationDateGroup[] {
  const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const startOfYesterday = startOfToday - 24 * 60 * 60 * 1000;

  const today: ConversationRecord[] = [];
  const yesterday: ConversationRecord[] = [];
  const earlier: ConversationRecord[] = [];

  for (const item of records) {
    const ts = Date.parse(item.updatedAt || item.createdAt || '');
    if (!Number.isFinite(ts) || ts >= startOfToday) {
      today.push(item);
    } else if (ts >= startOfYesterday) {
      yesterday.push(item);
    } else {
      earlier.push(item);
    }
  }

  const groups: ConversationDateGroup[] = [];
  if (today.length > 0) groups.push({ label: '今天', items: today });
  if (yesterday.length > 0) groups.push({ label: '昨天', items: yesterday });
  if (earlier.length > 0) groups.push({ label: '更早', items: earlier });
  return groups;
}
