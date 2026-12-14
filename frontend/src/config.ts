import type { Schemas } from './apiTypes';

export type AppConfig = Schemas['ConfigOut'];

// The app's settings (/api/config: where the hub is, the default language, the picture limits). Several parts of the
// page need them; they are asked for once per page load, since on a busy NAS every request to the backend costs. A
// failed load is forgotten, so the next caller asks again
let loading: Promise<AppConfig> | null = null;

export function loadConfig(): Promise<AppConfig> {
    if (!loading) {
        // Imported here, not at the top: api.ts uses this file too, and the test setup (no browser) forgets it
        loading = import('./api').then(({ default: api }) => api.get<AppConfig>('/api/config')).then(({ data }) => data);
        loading.catch(() => {
            loading = null;
        });
    }
    return loading;
}

// Tests start without remembered settings
export function forgetConfig(): void {
    loading = null;
}
