import type { SVGProps } from 'react';

const AVATAR_PALETTES = [
  { bg: '#DBEAFE', fg: '#1D4ED8', border: '#BFDBFE' },
  { bg: '#E0E7FF', fg: '#4338CA', border: '#C7D2FE' },
  { bg: '#DCFCE7', fg: '#15803D', border: '#BBF7D0' },
  { bg: '#FEF3C7', fg: '#B45309', border: '#FDE68A' },
  { bg: '#FCE7F3', fg: '#BE185D', border: '#FBCFE8' },
  { bg: '#E0F2FE', fg: '#0369A1', border: '#BAE6FD' }
] as const;

const COVER_GRADIENTS = [
  'linear-gradient(135deg, #0F172A 0%, #1E3A8A 100%)',
  'linear-gradient(135deg, #1E1B4B 0%, #4338CA 100%)',
  'linear-gradient(135deg, #064E3B 0%, #0F766E 100%)',
  'linear-gradient(135deg, #3B0764 0%, #6D28D9 100%)',
  'linear-gradient(135deg, #451A03 0%, #B45309 100%)',
  'linear-gradient(135deg, #111827 0%, #334155 100%)'
] as const;

function hashText(text: string): number {
  let hash = 0;
  for (let i = 0; i < text.length; i += 1) {
    hash = (hash * 31 + text.charCodeAt(i)) | 0;
  }
  return Math.abs(hash);
}

export function UserAvatar({ name, size = 'md' }: { name: string; size?: 'sm' | 'md' | 'lg' }) {
  const clean = (name || '玩家').trim();
  const initial = Array.from(clean)[0]?.toUpperCase() ?? 'U';
  const palette = AVATAR_PALETTES[hashText(clean) % AVATAR_PALETTES.length];
  return (
    <span
      className={`xlh-avatar xlh-avatar-${size}`}
      aria-hidden="true"
      style={{
        backgroundColor: palette.bg,
        color: palette.fg,
        borderColor: palette.border
      }}
    >
      {initial}
    </span>
  );
}

export function GameCoverTile({
  name,
  coverUrl,
  size = 'md'
}: {
  name: string;
  coverUrl?: string;
  size?: 'sm' | 'md' | 'banner';
}) {
  const clean = (name || 'Game').trim();
  const label = Array.from(clean).slice(0, 2).join('').toUpperCase();
  const bg = COVER_GRADIENTS[hashText(clean) % COVER_GRADIENTS.length];
  if (coverUrl) {
    return (
      <span className={`xlh-game-tile xlh-game-tile-${size}`} aria-hidden="true">
        <img src={coverUrl} alt="" width={size === 'sm' ? 40 : 320} height={size === 'sm' ? 40 : 140} loading="lazy" />
      </span>
    );
  }
  return (
    <span className={`xlh-game-tile xlh-game-tile-${size}`} aria-hidden="true" style={{ background: bg }}>
      <span className="xlh-game-tile-monogram">{label}</span>
    </span>
  );
}

/* Crisp 24x24 Lucide-aligned Vector Icons (1.8px stroke, zero raw glyphs) */
type IconProps = SVGProps<SVGSVGElement>;

function baseProps(props: IconProps): IconProps {
  return {
    viewBox: '0 0 24 24',
    fill: 'none',
    stroke: 'currentColor',
    strokeWidth: 1.8,
    strokeLinecap: 'round',
    strokeLinejoin: 'round',
    'aria-hidden': 'true',
    ...props
  };
}

export function IconCompass(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <circle cx="12" cy="12" r="9" />
      <polygon points="15.8 8.2 13.7 13.7 8.2 15.8 10.3 10.3 15.8 8.2" />
    </svg>
  );
}

export function IconGamepad(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <line x1="6" x2="10" y1="12" y2="12" />
      <line x1="8" x2="8" y1="10" y2="14" />
      <line x1="15" x2="15.01" y1="13" y2="13" />
      <line x1="18" x2="18.01" y1="11" y2="11" />
      <rect width="20" height="12" x="2" y="6" rx="4" />
    </svg>
  );
}

export function IconSparkles(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <path d="M9.9 14.8 8.5 19l-1.4-4.2L2.9 13.4l4.2-1.4L8.5 7.8l1.4 4.2 4.2 1.4-4.2 1.4Z" />
      <path d="M18 4l.8 2.2L21 7l-2.2.8L18 10l-.8-2.2L15 7l2.2-.8L18 4Z" />
    </svg>
  );
}

export function IconPenLine(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <path d="M12 20h9" />
      <path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z" />
    </svg>
  );
}

export function IconSearch(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <circle cx="11" cy="11" r="7" />
      <path d="m20 20-3.5-3.5" />
    </svg>
  );
}

export function IconMessage(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <path d="M7.9 20A9 9 0 1 0 4 16.1L2 22Z" />
    </svg>
  );
}

export function IconThumbsUp(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <path d="M7 10v12" />
      <path d="M15 5.88 14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H4a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2h2.76a2 2 0 0 0 1.79-1.11L12 2a3.13 3.13 0 0 1 3 3.88Z" />
    </svg>
  );
}

export function IconAward(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <circle cx="12" cy="8" r="5" />
      <path d="M8.5 12.5 7 21l5-2.6L17 21l-1.5-8.5" />
    </svg>
  );
}

export function IconPlus(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <path d="M12 5v14M5 12h14" />
    </svg>
  );
}

export function IconTrash(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <path d="M3 6h18" />
      <path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6" />
      <path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2" />
    </svg>
  );
}

export function IconMaximize(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <polyline points="15 3 21 3 21 9" />
      <polyline points="9 21 3 21 3 15" />
      <line x1="21" x2="14" y1="3" y2="10" />
      <line x1="3" x2="10" y1="21" y2="14" />
    </svg>
  );
}

export function IconClose(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <path d="M18 6 6 18M6 6l12 12" />
    </svg>
  );
}

export function IconChevronRight(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <path d="m9 18 6-6-6-6" />
    </svg>
  );
}

export function IconArrowLeft(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <path d="m12 19-7-7 7-7" />
      <path d="M19 12H5" />
    </svg>
  );
}

export function IconLogOut(props: IconProps) {
  return (
    <svg {...baseProps(props)}>
      <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" />
      <polyline points="16 17 21 12 16 7" />
      <line x1="21" x2="9" y1="12" y2="12" />
    </svg>
  );
}
