# Lite Spec: Hide Payment, Order & Coupon UI Entries

- **Branch**: `feat/hide-commerce-ui`
- **Date**: 2026-12-14
- **Status**: COMPLETE

## Goal

Focus the XiaoLanHe web UI on game discovery / pricing lookup, community discussion, and the AI game assistant by hiding payment, order, and coupon entries (`优惠商店`, `我的订单`, `找优惠`) from the frontend UI while keeping all backend promotion/order/flash-sale APIs and retained `CommercePage` component tests intact for future re-enabling.

## Changes

- `frontend/xiaolanhe-web/src/App.tsx`: Gate commerce/order navigation buttons, Discover `找优惠` card, and `CommercePage` view behind `COMMERCE_UI_ENABLED = false`.
- `frontend/xiaolanhe-web/src/App.test.tsx`: Assert the 4 visible destinations (`发现游戏`, `游戏社区`, `游戏助手`, `账号`) and verify `优惠商店`, `我的订单`, and `找优惠` are not rendered.
- `frontend/xiaolanhe-web/src/components/ChatMessageList.tsx` & `styles.css`: Defer inline citation badges until streaming completes, increase vertical spacing between message list and composer, and add thumbs-up/thumbs-down feedback bar with optional dislike reason chips.
- `migrations/mysql/030_create_chat_feedback.sql`, `internal/usecase/chat.go`, `internal/adapter/mysql/conversation.go`, `internal/entry/http.go`, `internal/platform/metrics/registry.go`: Persist user feedback via `POST /api/chat/feedback` and export `xiaolanhe_assistant_feedback_total`.
- Backend `internal/promotion`, `internal/order`, `internal/flashsale` and `CommercePage.tsx` / `CommercePage.test.tsx` remain untouched.
