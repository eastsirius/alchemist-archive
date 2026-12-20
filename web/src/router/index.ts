import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { appBase } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

const routes: RouteRecordRaw[] = [
  {
    path: '/setup',
    name: 'setup',
    component: () => import('@/views/SetupView.vue'),
    meta: { public: true },
  },
  {
    path: '/login',
    name: 'login',
    component: () => import('@/views/LoginView.vue'),
    meta: { public: true },
  },
  {
    path: '/',
    component: () => import('@/layouts/MainLayout.vue'),
    children: [
      { path: '', redirect: { name: 'dashboard' } },
      { path: 'dashboard', name: 'dashboard', component: () => import('@/views/DashboardView.vue') },
      { path: 'archives', name: 'archives', component: () => import('@/views/ArchivesView.vue') },
      {
        path: 'archives/:id',
        name: 'archive-detail',
        component: () => import('@/views/ArchiveDetailView.vue'),
      },
      {
        path: 'archives/:id/preview',
        name: 'archive-preview',
        component: () => import('@/views/ArchivePreviewView.vue'),
      },
      {
        path: 'archives/:id/versions',
        redirect: (to) => ({ name: 'archive-preview', params: to.params, query: to.query }),
      },
      { path: 'tasks', name: 'tasks', component: () => import('@/views/TasksView.vue') },
      { path: 'runs', name: 'runs', component: () => import('@/views/RunsView.vue') },
      {
        path: 'admin/settings',
        name: 'admin-settings',
        component: () => import('@/views/AdminSettingsView.vue'),
        meta: { requiresAdmin: true },
      },
      {
        path: 'admin/users',
        name: 'admin-users',
        component: () => import('@/views/AdminUsersView.vue'),
        meta: { requiresAdmin: true },
      },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'not-found',
    component: () => import('@/views/NotFoundView.vue'),
    meta: { public: true },
  },
]

const router = createRouter({
  history: createWebHistory(appBase()),
  routes,
})

router.beforeEach(async (to) => {
  const app = useAppStore()
  if (!app.loaded) {
    try {
      await app.loadPublicInfo()
    } catch {
      /* 允许进入公开页面，由后续请求给出错误 */
    }
  }

  if (app.mode === 'standalone' && app.setupRequired && to.name !== 'setup') {
    return { name: 'setup' }
  }
  if (app.mode === 'standalone' && !app.setupRequired && to.name === 'setup') {
    return { name: 'login' }
  }
  if (app.mode === 'fnos' && to.name === 'setup') {
    return { name: 'dashboard' }
  }
  if (to.meta.public) {
    return true
  }

  const auth = useAuthStore()
  if (!auth.loaded) {
    try {
      await auth.fetchMe()
    } catch {
      return { name: 'login' }
    }
  }
  if (to.meta.requiresAdmin && !auth.isAdmin) {
    return { name: 'dashboard' }
  }
  return true
})

export default router
