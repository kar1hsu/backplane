import assert from 'node:assert/strict'
import test from 'node:test'
import { createMemoryHistory, createRouter } from 'vue-router'
import { menuAPIChanges, suggestMenuPages } from '../src/views/system/menu-editor.ts'

test('suggests registered pages by name or path without login, redirects, parameters or 404', () => {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', redirect: '/system/menu', meta: { title: '首页' } },
      { path: '/login', component: {}, meta: { title: '登录', noAuth: true } },
      { path: '/system/menu', component: {}, meta: { title: '菜单管理' } },
      { path: '/system/user/:id', component: {}, meta: { title: '用户详情' } },
      { path: '/:pathMatch(.*)*', component: {}, meta: { title: '页面不存在', noTab: true } },
    ],
  })
  const pages = [{ value: '/system/menu', title: '菜单管理' }]
  for (const query of ['', '菜单', ' MENU ']) {
    assert.deepEqual(suggestMenuPages(router.getRoutes(), query), pages)
  }
  assert.deepEqual(suggestMenuPages(router.getRoutes(), '/custom'), [])
})

test('only sends API bindings after an explicit edit, including clearing the last API', () => {
  assert.deepEqual(menuAPIChanges(null, []), {})
  assert.deepEqual(menuAPIChanges(null, [1]), {})
  assert.deepEqual(menuAPIChanges([], []), {})
  assert.deepEqual(menuAPIChanges([1, 2], [2, 1]), {})
  assert.deepEqual(menuAPIChanges([], [2]), { api_ids: [2] })
  assert.deepEqual(menuAPIChanges([1], [2]), { api_ids: [2] })
  assert.deepEqual(menuAPIChanges([2], []), { api_ids: [] })
})
