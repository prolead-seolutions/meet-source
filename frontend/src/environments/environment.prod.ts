export const environment = {
  production: true,
  // Relative API URL so nginx reverse proxy handles routing
  apiBaseUrl: '/api/v1',
  get wsBaseUrl(): string {
    if (typeof window !== 'undefined' && window.location) {
      const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
      return `${protocol}//${window.location.host}/ws`;
    }
    return 'ws://localhost:8080/ws';
  },
};
