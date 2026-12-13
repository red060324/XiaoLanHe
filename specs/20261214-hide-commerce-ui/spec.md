# Lite Spec: Hide Payment, Order & Coupon UI Entries

- **Branch**: `feat/hide-commerce-ui`
- **Date**: 2026-12-14
- **Status**: COMPLETE

## Goal

Focus the XiaoLanHe web UI on game discovery / pricing lookup, community discussion, and the AI game assistant by hiding payment, order, and coupon entries (`优惠商店`, `我的订单`, `找优惠`) from the frontend UI while keeping all backend promotion/order/flash-sale APIs and retained `CommercePage` component tests intact for future re-enabling.

## Changes

- `frontend/xiaolanhe-web/src/App.tsx`: Gate commerce/order navigation buttons, Discover `找优惠` card, and `CommercePage` view behind `COMMERCE_UI_ENABLED = false`.
- `frontend/xiaolanhe-web/src/App.test.tsx`: Assert the 4 visible destinations (`发现游戏`, `游戏社区`, `游戏助手`, `账号`) and verify `优惠商店`, `我的订单`, and `找优惠` are not rendered.
- Backend `internal/promotion`, `internal/order`, `internal/flashsale` and `CommercePage.tsx` / `CommercePage.test.tsx` remain untouched.
