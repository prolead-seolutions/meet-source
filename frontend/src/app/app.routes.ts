import { Routes } from '@angular/router';
import { authGuard } from './core/guards/auth.guard';

export const routes: Routes = [
  {
    path: 'login',
    loadComponent: () =>
      import('./features/auth/login.component').then((m) => m.LoginComponent),
    title: 'Sign In | ProLead Meet Console'
  },
  {
    path: 'register',
    loadComponent: () =>
      import('./features/auth/login.component').then((m) => m.LoginComponent),
    title: 'Create Account | ProLead Meet Console'
  },
  {
    path: '',
    canActivate: [authGuard],
    loadComponent: () =>
      import('./features/dev-portal/dev-portal').then((m) => m.DevPortalComponent),
    children: [
      {
        path: '',
        redirectTo: 'overview',
        pathMatch: 'full'
      },
      {
        path: 'overview',
        loadComponent: () =>
          import('./features/dev-portal/pages/overview/overview.component').then((m) => m.OverviewComponent),
        title: 'Overview | ProLead Meet Console'
      },
      {
        path: 'keys',
        loadComponent: () =>
          import('./features/dev-portal/pages/keys/keys.component').then((m) => m.KeysComponent),
        title: 'API Keys | ProLead Meet Console'
      },
      {
        path: 'rooms',
        loadComponent: () =>
          import('./features/dev-portal/pages/rooms/rooms.component').then((m) => m.RoomsComponent),
        title: 'Meeting Rooms | ProLead Meet Console'
      },
      {
        path: 'embed',
        loadComponent: () =>
          import('./features/dev-portal/pages/embed/embed.component').then((m) => m.EmbedComponent),
        title: 'Embed SDK Studio | ProLead Meet Console'
      },
      {
        path: 'webhooks',
        loadComponent: () =>
          import('./features/dev-portal/pages/webhooks/webhooks.component').then((m) => m.WebhooksComponent),
        title: 'Webhooks & Events | ProLead Meet Console'
      }
    ]
  },
  {
    path: 'meet/:code',
    loadComponent: () =>
      import('./features/lobby/lobby').then((m) => m.LobbyComponent),
    title: 'Pre-Join Lobby | ProLead Meet'
  },
  {
    path: 'room/:code',
    loadComponent: () =>
      import('./features/meeting/meeting').then((m) => m.MeetingComponent),
    title: 'Live Meeting | ProLead Meet'
  },
  {
    path: '**',
    redirectTo: ''
  }
];
