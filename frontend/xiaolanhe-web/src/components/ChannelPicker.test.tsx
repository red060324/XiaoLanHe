import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { ChannelPicker, CommunityAdmin, ChannelSidebar } from './ChannelPicker';

const api = vi.hoisted(() => ({
  listChannels: vi.fn(),
  listTopics: vi.fn(),
  followChannel: vi.fn(),
  savePresets: vi.fn(),
  saveOfficialChannel: vi.fn()
}));
vi.mock('../lib/api', () => api);
const apex = {
  key: 'game:29',
  name: 'Apex 英雄',
  kind: 'game',
  enabled: true,
  followed: false,
  replyCount: 1,
  postCount: 6,
  iconUrl: ''
};
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});
it('ignores late results from other views and allows choosing an unfollowed game', async () => {
  let finish!: (page: unknown) => void;
  api.listChannels
    .mockReturnValueOnce(
      new Promise((resolve) => {
        finish = resolve;
      })
    )
    .mockResolvedValueOnce({ items: [apex] });
  const pick = vi.fn();
  render(<ChannelPicker viewer="7" selected={[]} onPick={pick} close={vi.fn()} onFollow={vi.fn()} />);
  await waitFor(() => expect(api.listChannels).toHaveBeenCalledOnce());
  fireEvent.change(screen.getByLabelText('搜索分区'), { target: { value: 'Apex' } });
  await screen.findByText('Apex 英雄');
  await act(async () => finish({ items: [] }));
  fireEvent.click(screen.getByText('Apex 英雄'));
  expect(pick).toHaveBeenCalledWith(apex);
  expect(api.followChannel).not.toHaveBeenCalled();
});
it('loads follows on a fresh visit and removes private state when signed out', async () => {
  api.listChannels.mockResolvedValue({ items: [{ ...apex, followed: true }] });
  const { rerender } = render(<ChannelSidebar viewer="7" select={vi.fn()} login={vi.fn()} />);
  await screen.findByText('Apex 英雄');
  rerender(<ChannelSidebar viewer={null} select={vi.fn()} login={vi.fn()} />);
  expect(screen.queryByText('Apex 英雄')).toBeNull();
});
it('saves an official channel and an ordered list of presets', async () => {
  api.listChannels.mockResolvedValue({ items: [] });
  api.listTopics.mockResolvedValue({
    items: [
      { name: '攻略', official: true },
      { name: '玩家自建', official: false }
    ]
  });
  api.saveOfficialChannel.mockResolvedValue({ ...apex, key: 'official:5', name: '硬件' });
  render(<CommunityAdmin />);
  fireEvent.click(screen.getByText('社区分区与推荐话题'));
  fireEvent.change(await screen.findByLabelText('分区名称'), { target: { value: '硬件' } });
  fireEvent.click(screen.getByText('保存分区'));
  await screen.findByText('分区已保存');
  expect(api.saveOfficialChannel).toHaveBeenCalledWith('', '硬件', '', true);
  const field = screen.getByLabelText(/官方推荐话题/);
  expect(field).toHaveValue('攻略');
  fireEvent.change(field, { target: { value: '攻略\n闲聊' } });
  fireEvent.click(screen.getByText('保存推荐话题'));
  await screen.findByText('推荐话题已保存');
  expect(api.savePresets).toHaveBeenCalledWith(['攻略', '闲聊']);
});
