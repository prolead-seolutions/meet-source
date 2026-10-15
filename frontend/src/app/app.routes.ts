import { Routes } from '@angular/router';

export const routes: Routes = [
  {
    path: '',
    loadComponent: () =>
      import('./features/dev-portal/dev-portal').then((m) => m.DevPortalComponent),
    title: 'Developer Console | ProLead Meet'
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
