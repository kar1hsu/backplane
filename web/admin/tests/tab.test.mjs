import assert from 'node:assert/strict'
import test from 'node:test'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useTabStore } from '../src/store/tab.ts'

test('tabs restore the latest configuration filter without duplicating a view', async () => {
  setActivePinia(createPinia())
  const store = useTabStore()
  const logs = '/system/operlog'
  const settings = '/system/config'
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [logs, settings, '/dashboard'].map(path => ({ path, name: path, component: {} })),
  })
  router.afterEach(({ path, fullPath, name }) => store.addTab({ path, fullPath, name, title: path }))
  const logTab = () => store.tabs.find(t => t.path === logs)
  await router.push(logs + '?config_key=site.name')
  await router.push('/dashboard')
  await router.push(logTab().fullPath)
  assert.equal(router.currentRoute.value.query.config_key, 'site.name')
  await router.replace(logs + '?config_key=site.resource_domain#changes')
  assert.equal(store.tabs.filter(t => t.path === logs).length, 1)
  await router.push(settings + '?key=site.name')
  await router.push(store.removeTab(settings))
  assert.equal(router.currentRoute.value.fullPath, logs + '?config_key=site.resource_domain#changes')
  assert.equal(store.activeTab, logs)
  await router.replace(logs)
  assert.equal(logTab().fullPath, logs)
  assert.equal(store.closeAll(), '/dashboard')
})
