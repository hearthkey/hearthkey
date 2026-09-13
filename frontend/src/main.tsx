import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { RouterProvider, createRouter } from '@tanstack/react-router'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { DirectionProvider } from '@base-ui/react/direction-provider'

import { routeTree } from './routeTree.gen'
import { applyDirection } from './lib/direction'
import { getLocale } from './paraglide/runtime'
import './styles.css'

const queryClient = new QueryClient({
  defaultOptions: { queries: { staleTime: 5_000, retry: 1 } },
})

const router = createRouter({
  routeTree,
  context: { queryClient },
  defaultPreload: 'intent',
  defaultPreloadStaleTime: 0, // let React Query own caching
  scrollRestoration: true,
})

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router
  }
}

const direction = applyDirection(getLocale())

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <DirectionProvider direction={direction}>
        <RouterProvider router={router} />
      </DirectionProvider>
    </QueryClientProvider>
  </StrictMode>,
)
