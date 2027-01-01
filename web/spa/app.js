import PocketBase from '/spa/pocketbase.es.js';

const pb = new PocketBase(window.location.origin);
pb.autoCancellation(false);

const app = document.getElementById('app');
let rtSubs = [];
let rtTimer = null;
async function startRealtime() {
    if (rtSubs.length || !state.me) return;
    for (const col of ['episodes', 'user_movies', 'user_shows', 'shows', 'movies', 'season_episodes', 'episode_details', 'upcoming_cache']) {
        try {
            await pb.collection(col).subscribe('*', () => {
                if (['/settings', '/search', '/admin'].includes(state.route.path)) return;
                clearTimeout(rtTimer);
                rtTimer = setTimeout(() => renderRoute(), 600);
            });
            rtSubs.push(col);
        } catch { /* realtime optional */ }
    }
}
function stopRealtime() {
    for (const col of rtSubs) {
        try { pb.collection(col).unsubscribe('*'); } catch { /* ignore */ }
    }
    rtSubs = [];
}
const state = {
    status: null,
    me: null,
    lang: 'es',
    route: parseHash(),
    dashPage: 1,
};

const I18N = {
    es: {
        dashboard: 'Inicio', shows: 'Series', movies: 'Películas', upcoming: 'Próximos',
        timeline: 'Historial', search: 'Buscar', settings: 'Ajustes', admin: 'Administrar',
        logout: 'Salir', login: 'Entrar', register: 'Crear cuenta', username: 'Usuario',
        password: 'Contraseña', email: 'Email', loading: 'Cargando…',
        continue_watching: 'Continuar viendo', new_seasons: 'Nuevas temporadas',
        mark_watched: 'Marcar vista', snooze: 'Posponer', load_more: 'Cargar más',
        favorites: 'Favoritos', archived: 'Archivados', all: 'Todas', watching: 'En curso',
        completed: 'Completadas', no_shows: 'No hay series.', no_movies: 'No hay películas.',
        watchlist: 'Pendientes', watched: 'Vistas', mark_unwatched: 'Quitar de vistas',
        add_watchlist: 'Añadir a pendientes', mark_movie_watched: 'Marcar como vista',
        watched_on: 'Vista el', save: 'Guardar', season: 'Temporada', mark_season: 'Marcar temporada',
        unmark_season: 'Desmarcar temporada', refresh_metadata: 'Actualizar metadatos',
        fill_aired: 'Rellenar emitidos', available_on: 'Disponible en', episodes_seen: 'episodios',
        stats: 'Estadísticas', total_shows: 'Series', followed: 'Siguiendo', total_episodes: 'Episodios',
        total_movies: 'Películas', total_runtime: 'Tiempo total', activity: 'Actividad mensual',
        month: 'Mes', count: 'Cantidad', runtime: 'Tiempo', calendar: 'Calendario',
        prev: 'Anterior', next: 'Siguiente', today: 'Hoy', no_activity: 'Sin actividad.',
        upcoming_empty: 'No hay próximos episodios.', air_date: 'Emisión',
        search_placeholder: 'Buscar series y películas…', local_results: 'En tu biblioteca',
        tmdb_results: 'Resultados TMDB', add: 'Añadir', add_show: 'Añadir serie', add_movie: 'Añadir película',
        language: 'Idioma', theme: 'Tema', region: 'Región', system: 'Sistema', light: 'Claro', dark: 'Oscuro', ios: 'iOS',
        api_keys: 'API Keys (MCP)', key_name: 'Nombre', scopes: 'Permisos', create_key: 'Crear key',
        delete: 'Eliminar', copy_now: 'Copia esta key ahora (no se volverá a mostrar)',
        magic_login: 'Login por magic link', forgot_password: 'Recuperar contraseña',
        magic_hint: 'Te enviaremos un enlace de acceso a tu email.',
        with_password: 'Entrar con contraseña', with_magic: 'Entrar con magic link',
        no_login_methods: 'No hay métodos de acceso habilitados.',
        oidc_login_prefix: 'Entrar con', or: 'o', oidc_only_hint: 'Accede con tu proveedor OIDC.',
        oidc_section: 'OIDC (OpenID Connect)', oidc_enabled: 'Permitir login con OIDC',
        oidc_display_name: 'Nombre visible', oidc_issuer: 'Issuer URL o URL de descubrimiento', oidc_client_id: 'Client ID',
        oidc_issuer_help: 'Puedes indicar el issuer (https://id.example.com) o la URL completa de descubrimiento (https://id.example.com/.well-known/openid-configuration).',
        oidc_groups_claim: 'Claim de grupos', oidc_admin_groups: 'Grupos admin',
        oidc_groups_claim_help: 'Nombre del claim que contiene los grupos (por defecto groups).',
        oidc_admin_groups_help: 'Lista separada por comas. Si el claim de grupos del usuario contiene alguno de estos grupos, se marca como administrador al iniciar sesión por OIDC.',
        oidc_client_secret: 'Client Secret', oidc_secret_placeholder: 'Dejar vacío para mantener el actual',
        oidc_redirect_uri: 'Redirect URI a registrar en el proveedor',
        oidc_help: 'Los usuarios nuevos se crean automáticamente al entrar por OIDC. Las cuentas existentes se enlazan por email verificado. El registro con contraseña sigue dependiendo de «Permitir registro».',
        import_tvtime: 'Importar TVTime', import_history: 'Importar historial Netflix',
        pocketbase_admin: 'Admin PocketBase', email_optional: 'Email (opcional)',
        auth_settings: 'Configuración de auth', tmdb_key: 'TMDB API Key', smtp_url: 'SMTP URL',
        watchlog_url: 'URL pública', registration: 'Permitir registro', password_login: 'Permitir contraseña',
        magic_link: 'Permitir magic link', default_login: 'Login por defecto',
        users: 'Usuarios', block: 'Bloquear', unblock: 'Desbloquear', invites: 'Invitaciones',
        invite_email: 'Invitar por email', invite: 'Invitar', revoke: 'Revocar',
        invite_link: 'Enlace de invitación', saved: 'Guardado', error: 'Error',
        login_error: 'Credenciales incorrectas o cuenta bloqueada', register_error: 'No se pudo crear la cuenta',
        setup_required: 'La instalación inicial no está completada.', go_setup: 'Ir al asistente de instalación',
        no_description: 'Sin descripción.', select_episode: 'Episodio', none: '—',
    },
    en: {
        dashboard: 'Home', shows: 'Shows', movies: 'Movies', upcoming: 'Upcoming',
        timeline: 'History', search: 'Search', settings: 'Settings', admin: 'Admin',
        logout: 'Logout', login: 'Sign in', register: 'Create account', username: 'Username',
        password: 'Password', email: 'Email', loading: 'Loading…',
        continue_watching: 'Continue watching', new_seasons: 'New seasons',
        mark_watched: 'Mark watched', snooze: 'Snooze', load_more: 'Load more',
        favorites: 'Favorites', archived: 'Archived', all: 'All', watching: 'Watching',
        completed: 'Completed', no_shows: 'No shows.', no_movies: 'No movies.',
        watchlist: 'Watchlist', watched: 'Watched', mark_unwatched: 'Unmark watched',
        add_watchlist: 'Add to watchlist', mark_movie_watched: 'Mark as watched',
        watched_on: 'Watched on', save: 'Save', season: 'Season', mark_season: 'Mark season',
        unmark_season: 'Unmark season', refresh_metadata: 'Refresh metadata',
        fill_aired: 'Fill aired', available_on: 'Available on', episodes_seen: 'episodes',
        stats: 'Stats', total_shows: 'Shows', followed: 'Following', total_episodes: 'Episodes',
        total_movies: 'Movies', total_runtime: 'Total time', activity: 'Monthly activity',
        month: 'Month', count: 'Count', runtime: 'Time', calendar: 'Calendar',
        prev: 'Previous', next: 'Next', today: 'Today', no_activity: 'No activity.',
        upcoming_empty: 'No upcoming episodes.', air_date: 'Air date',
        search_placeholder: 'Search shows and movies…', local_results: 'In your library',
        tmdb_results: 'TMDB results', add: 'Add', add_show: 'Add show', add_movie: 'Add movie',
        language: 'Language', theme: 'Theme', region: 'Region', system: 'System', light: 'Light', dark: 'Dark', ios: 'iOS',
        api_keys: 'API Keys (MCP)', key_name: 'Name', scopes: 'Scopes', create_key: 'Create key',
        delete: 'Delete', copy_now: 'Copy this key now (it won\'t be shown again)',
        magic_login: 'Magic link login', forgot_password: 'Forgot password',
        magic_hint: 'We will email you a sign-in link.',
        with_password: 'Sign in with password', with_magic: 'Sign in with magic link',
        no_login_methods: 'No login methods enabled.',
        oidc_login_prefix: 'Sign in with', or: 'or', oidc_only_hint: 'Sign in with your OIDC provider.',
        oidc_section: 'OIDC (OpenID Connect)', oidc_enabled: 'Allow OIDC login',
        oidc_display_name: 'Display name', oidc_issuer: 'Issuer URL or discovery URL', oidc_client_id: 'Client ID',
        oidc_issuer_help: 'You can enter the issuer (https://id.example.com) or the full discovery URL (https://id.example.com/.well-known/openid-configuration).',
        oidc_groups_claim: 'Groups claim', oidc_admin_groups: 'Admin groups',
        oidc_groups_claim_help: 'Claim name containing the groups (default groups).',
        oidc_admin_groups_help: 'Comma-separated list. If the user groups claim contains any of these groups, they are marked as admin when signing in with OIDC.',
        oidc_client_secret: 'Client Secret', oidc_secret_placeholder: 'Leave empty to keep current secret',
        oidc_redirect_uri: 'Redirect URI to register at the provider',
        oidc_help: 'New users are created automatically when signing in with OIDC. Existing accounts are linked by verified email. Password registration still depends on "Allow registration".',
        import_tvtime: 'Import TVTime', import_history: 'Import Netflix history',
        pocketbase_admin: 'PocketBase admin', email_optional: 'Email (optional)',
        auth_settings: 'Auth settings', tmdb_key: 'TMDB API Key', smtp_url: 'SMTP URL',
        watchlog_url: 'Public URL', registration: 'Allow registration', password_login: 'Allow password login',
        magic_link: 'Allow magic link', default_login: 'Default login',
        users: 'Users', block: 'Block', unblock: 'Unblock', invites: 'Invitations',
        invite_email: 'Invite by email', invite: 'Invite', revoke: 'Revoke',
        invite_link: 'Invitation link', saved: 'Saved', error: 'Error',
        login_error: 'Wrong credentials or blocked account', register_error: 'Could not create account',
        setup_required: 'Initial setup is not complete.', go_setup: 'Open setup wizard',
        no_description: 'No description.', select_episode: 'Episode', none: '—',
    }
};

function t(key) {
    return (I18N[state.lang] && I18N[state.lang][key]) || I18N.es[key] || key;
}

function esc(value) {
    return String(value ?? '').replace(/[&<>"']/g, (c) => ({
        '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
    })[c]);
}

// Route TMDB images through the server cache (PocketBase filesystem storage).
function imgUrl(url) {
    if (!url) return '';
    const marker = '/t/p/';
    const idx = url.indexOf(marker);
    if (idx === -1) return url;
    return '/static/cache/images/' + url.slice(idx + marker.length);
}

function parseHash() {
    const raw = window.location.hash.replace(/^#/, '') || '/';
    const [path, qs = ''] = raw.split('?');
    return { path: path || '/', query: Object.fromEntries(new URLSearchParams(qs)) };
}

function go(hash) {
    if (window.location.hash === hash) {
        state.route = parseHash();
        renderRoute();
    } else {
        window.location.hash = hash;
        state.route = parseHash();
        // hashchange event will render the new route.
    }
}

function toast(msg) {
    let el = document.getElementById('wl-toast');
    if (!el) {
        el = document.createElement('div');
        el.id = 'wl-toast';
        el.className = 'toast';
        document.body.appendChild(el);
    }
    el.textContent = msg;
    el.style.display = 'block';
    clearTimeout(el._timer);
    el._timer = setTimeout(() => { el.style.display = 'none'; }, 3000);
}

function applyTheme(theme) {
    const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
    const isIOS = theme === 'ios';
    const dark = theme === 'dark' || ((theme === 'system' || isIOS || !theme) && prefersDark);
    document.documentElement.classList.toggle('dark', dark);
    document.documentElement.classList.toggle('theme-ios', isIOS);
    if (theme) localStorage.setItem('wl_theme', theme);
}

function fmtName(obj, lang = state.lang) {
    if (!obj) return '';
    if (lang === 'en') return obj.name_en || obj.nameEN || obj.show_name_en || obj.show_name || obj.name || '';
    return obj.name_es || obj.show_name_es || obj.name || obj.show_name || obj.name_en || obj.nameEN || obj.show_name_en || '';
}

function fmtDate(d) {
    return d ? String(d).slice(0, 10) : '';
}

function fmtDT(d) {
    if (!d) return '';
    return String(d).replace(' ', 'T').slice(0, 16);
}

function nowLocal() {
    const d = new Date();
    const pad = (n) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

function localFromInput(v) {
    if (!v) return '';
    return String(v).replace('T', ' ').slice(0, 19) + (String(v).length === 16 ? ':00' : '');
}

function fmtRuntime(mins) {
    const m = Number(mins || 0);
    if (!m) return '0m';
    const d = Math.floor(m / 1440);
    const h = Math.floor((m % 1440) / 60);
    const r = m % 60;
    if (d > 0) return `${d}d ${h}h`;
    if (h > 0) return `${h}h ${r}m`;
    return `${r}m`;
}

async function api(path, opts = {}) {
    const headers = { ...(opts.headers || {}) };
    if (pb.authStore.token) headers.Authorization = `Bearer ${pb.authStore.token}`;
    let body = opts.body;
    if (body && typeof body === 'object' && !(body instanceof URLSearchParams) && !(body instanceof FormData)) {
        headers['Content-Type'] = 'application/json';
        body = JSON.stringify(body);
    }
    const res = await fetch(path, { ...opts, headers, body });
    const text = await res.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch { data = text; }
    if (!res.ok) {
        if (res.status === 401) {
            pb.authStore.clear();
            state.me = null;
        }
        const msg = (data && (data.error || data.message)) || res.statusText;
        throw new Error(msg);
    }
    return data;
}

function pbError(err) {
    const data = err && err.response && err.response.data;
    if (data) {
        const first = Object.values(data)[0];
        if (first && first.message) return first.message;
    }
    return (err && err.message) || 'Error';
}

// ---------------- Auth ----------------

function renderAuth(mode = 'login', error = '') {
    const status = state.status || {};
    const canRegister = status.auth_registration !== false;
    const passwordEnabled = status.auth_password !== false;
    const magicEnabled = status.auth_magic_link !== false;
    const oidcEnabled = status.auth_oidc === true;
    const oidcName = status.oidc_display_name || 'OIDC';
    const oidcOnly = oidcEnabled && !passwordEnabled && !magicEnabled;
    const defaultMagic = status.auth_default_login === 'magic';
    const magicPrimary = magicEnabled && (defaultMagic || !passwordEnabled);

    const magicForm = `
            <form id="magic-login-form" class="space-y-4">
                <input id="magic-login-username" required autocomplete="username" placeholder="${esc(t('username'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
                <button class="w-full py-2 text-xs uppercase tracking-widest bg-black text-white hover:bg-wl-dark transition-colors">${esc(t('magic_login'))}</button>
                <p class="text-xs text-wl-gray text-center">${esc(t('magic_hint'))}</p>
            </form>
            <div id="magic-login-msg" class="mt-3 text-xs"></div>`;
    const passwordForm = `
            <form id="login-form" class="space-y-4">
                <input id="login-identity" required autocomplete="username" placeholder="${esc(t('username'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
                <input id="login-password" type="password" required autocomplete="current-password" placeholder="${esc(t('password'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
                <button class="w-full py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white transition-colors">${esc(t('login'))}</button>
            </form>`;

    let loginHtml = '';
    if (magicPrimary) {
        loginHtml = magicForm + (passwordEnabled ? `
            <details class="mt-4 border-t border-wl-border pt-4">
                <summary class="text-xs uppercase tracking-widest text-wl-gray cursor-pointer hover:text-black">${esc(t('with_password'))}</summary>
                <div class="mt-4 space-y-4">
                    ${passwordForm}
                    <div class="text-center text-[10px] uppercase tracking-widest text-wl-gray">
                        <a href="#/forgot-password" class="hover:text-black">${esc(t('forgot_password'))}</a>
                    </div>
                </div>
            </details>` : '');
    } else if (passwordEnabled) {
        loginHtml = passwordForm + `
            <div class="mt-4 flex justify-between text-[10px] uppercase tracking-widest text-wl-gray">
                <a href="#/forgot-password" class="hover:text-black">${esc(t('forgot_password'))}</a>
                ${magicEnabled ? `<a href="#/magic-login" class="hover:text-black">${esc(t('magic_login'))}</a>` : ''}
            </div>`;
    } else if (magicEnabled) {
        loginHtml = magicForm;
    } else if (oidcEnabled) {
        loginHtml = '';
    } else {
        loginHtml = `<p class="text-xs text-center text-wl-gray">${esc(t('no_login_methods'))}</p>`;
    }

    app.innerHTML = `
    <div class="min-h-screen flex items-center justify-center px-4">
        <div class="w-full max-w-sm">
            <h1 class="text-2xl font-serif tracking-widest uppercase text-center mb-2">WatchLog</h1>
            <p class="text-xs uppercase tracking-widest text-wl-gray text-center mb-8">${esc(t('dashboard'))}</p>
            ${error ? `<div class="border border-red-400 text-red-600 text-xs p-3 mb-4">${esc(error)}</div>` : ''}
            ${oidcEnabled ? `
            <button id="oidc-login" type="button" class="w-full py-2 ${oidcOnly ? '' : 'mb-4'} text-xs uppercase tracking-widest bg-black text-white hover:bg-wl-dark transition-colors">${esc(t('oidc_login_prefix'))} ${esc(oidcName)}</button>
            ${(!oidcOnly && (passwordEnabled || magicEnabled || canRegister)) ? `<div class="flex items-center gap-2 mb-6 text-[10px] uppercase tracking-widest text-wl-gray"><span class="flex-1 border-t border-wl-border"></span>${esc(t('or'))}<span class="flex-1 border-t border-wl-border"></span></div>` : ''}` : ''}
            ${oidcOnly ? '' : `<div class="flex border border-wl-border mb-6">
                <button id="tab-login" class="flex-1 py-2 text-xs uppercase tracking-widest ${mode === 'login' ? 'bg-black text-white' : ''}">${esc(t('login'))}</button>
                ${canRegister ? `<button id="tab-register" class="flex-1 py-2 text-xs uppercase tracking-widest ${mode === 'register' ? 'bg-black text-white' : ''}">${esc(t('register'))}</button>` : ''}
            </div>
            ${mode === 'login' ? loginHtml : `
            <form id="register-form" class="space-y-4">
                <input id="reg-username" required placeholder="${esc(t('username'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
                <input id="reg-email" type="email" placeholder="${esc(t('email_optional'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
                <input id="reg-password" type="password" required minlength="8" placeholder="${esc(t('password'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
                <button class="w-full py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white transition-colors">${esc(t('register'))}</button>
            </form>`}`}
        </div>
    </div>`;
    document.getElementById('tab-login')?.addEventListener('click', () => renderAuth('login'));
    document.getElementById('tab-register')?.addEventListener('click', () => renderAuth('register'));
    document.getElementById('oidc-login')?.addEventListener('click', async () => {
        const btn = document.getElementById('oidc-login');
        if (btn) btn.disabled = true;
        try {
            await pb.collection('users').authWithOAuth2({ provider: 'oidc' });
            state.me = await api('/api/me');
            state.lang = state.me.lang || 'es';
            applyTheme(state.me.theme);
            startRealtime();
            toast(t('login'));
            renderRoute();
        } catch (err) {
            renderAuth('login', pbError(err) || t('login_error'));
        }
    });
    document.getElementById('magic-login-form')?.addEventListener('submit', async (e) => {
        e.preventDefault();
        const username = document.getElementById('magic-login-username').value.trim();
        const msg = document.getElementById('magic-login-msg');
        try {
            await api('/api/magic-login', { method: 'POST', body: { username } });
            if (msg) msg.innerHTML = `<div class="border border-wl-border p-3">${esc(t('saved'))}</div>`;
        } catch (err) {
            if (msg) msg.innerHTML = `<div class="border border-red-400 text-red-600 p-3">${esc(err.message)}</div>`;
        }
    });
    document.getElementById('login-form')?.addEventListener('submit', async (e) => {
        e.preventDefault();
        const identity = document.getElementById('login-identity').value.trim();
        const password = document.getElementById('login-password').value;
        try {
            await pb.collection('users').authWithPassword(identity, password);
            state.me = await api('/api/me');
            state.lang = state.me.lang || 'es';
            applyTheme(state.me.theme);
            startRealtime();
            toast(t('login'));
            renderRoute();
        } catch (err) {
            renderAuth('login', t('login_error'));
        }
    });
    document.getElementById('register-form')?.addEventListener('submit', async (e) => {
        e.preventDefault();
        const username = document.getElementById('reg-username').value.trim();
        const email = document.getElementById('reg-email').value.trim();
        const password = document.getElementById('reg-password').value;
        try {
            await pb.collection('users').create({ username, email, password, passwordConfirm: password });
            await pb.collection('users').authWithPassword(username, password);
            state.me = await api('/api/me');
            state.lang = state.me.lang || 'es';
            applyTheme(state.me.theme);
            startRealtime();
            toast(t('register'));
            renderRoute();
        } catch (err) {
            renderAuth('register', pbError(err) || t('register_error'));
        }
    });
}

// ---------------- Shell ----------------

function shellHtml(inner) {
    const admin = state.me && state.me.is_admin ? `<a href="#/admin" class="nav-link text-xs uppercase tracking-widest">${esc(t('admin'))}</a>` : '';
    return `
    <div class="min-h-full">
        <header class="border-b border-wl-border dark:border-wl-dark">
            <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
                <div class="flex h-16 sm:h-20 items-center justify-between">
                    <a href="#/" class="text-xl sm:text-2xl font-serif tracking-widest uppercase">WatchLog</a>
                    <nav class="hidden lg:flex items-center gap-5 xl:gap-7">
                        <a href="#/" class="nav-link text-xs uppercase tracking-widest">${esc(t('dashboard'))}</a>
                        <a href="#/shows" class="nav-link text-xs uppercase tracking-widest">${esc(t('shows'))}</a>
                        <a href="#/movies" class="nav-link text-xs uppercase tracking-widest">${esc(t('movies'))}</a>
                        <a href="#/upcoming" class="nav-link text-xs uppercase tracking-widest">${esc(t('upcoming'))}</a>
                        <a href="#/timeline" class="nav-link text-xs uppercase tracking-widest">${esc(t('timeline'))}</a>
                        <a href="#/search" class="nav-link text-xs uppercase tracking-widest">${esc(t('search'))}</a>
                        ${admin}
                        <a href="#/settings" class="nav-link text-xs uppercase tracking-widest">${esc(t('settings'))}</a>
                        <button onclick="window.wl.logout()" class="text-xs uppercase tracking-widest text-wl-gray hover:text-black">${esc(t('logout'))}</button>
                    </nav>
                    <button onclick="document.getElementById('mnav').classList.toggle('hidden')" class="lg:hidden p-2">☰</button>
                </div>
            </div>
            <nav id="mnav" class="hidden lg:hidden border-t border-wl-border px-4 py-4 grid grid-cols-2 gap-3">
                <a href="#/" class="text-xs uppercase tracking-widest py-1">${esc(t('dashboard'))}</a>
                <a href="#/shows" class="text-xs uppercase tracking-widest py-1">${esc(t('shows'))}</a>
                <a href="#/movies" class="text-xs uppercase tracking-widest py-1">${esc(t('movies'))}</a>
                <a href="#/upcoming" class="text-xs uppercase tracking-widest py-1">${esc(t('upcoming'))}</a>
                <a href="#/timeline" class="text-xs uppercase tracking-widest py-1">${esc(t('timeline'))}</a>
                <a href="#/search" class="text-xs uppercase tracking-widest py-1">${esc(t('search'))}</a>
                <a href="#/settings" class="text-xs uppercase tracking-widest py-1">${esc(t('settings'))}</a>
                ${admin}
                <button onclick="window.wl.logout()" class="text-left text-xs uppercase tracking-widest py-1 text-wl-gray">${esc(t('logout'))}</button>
            </nav>
        </header>
        <main id="page" class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8 py-8">${inner}</main>
    </div>`;
}

function setPage(html) {
    const page = document.getElementById('page');
    if (page) page.innerHTML = html;
}

function loadingHtml() {
    return `<div class="py-16 text-center text-xs uppercase tracking-widest text-wl-gray"><span class="spinner"></span> ${esc(t('loading'))}</div>`;
}

function errorHtml(err) {
    return `<div class="border border-red-400 text-red-600 text-xs p-4">${esc(err && err.message ? err.message : String(err))}</div>`;
}

// ---------------- Router ----------------

function renderSetup(step = 1, error = '') {
    if (step === 1) {
        app.innerHTML = `<div class="min-h-screen flex items-center justify-center px-4">
            <div class="w-full max-w-sm">
                <h1 class="text-2xl font-serif tracking-widest uppercase text-center mb-6">WatchLog · Setup</h1>
                ${error ? `<div class="border border-red-400 text-red-600 text-xs p-3 mb-4">${esc(error)}</div>` : ''}
                <form id="setup1-form" class="space-y-3">
                    <input id="s1-user" required placeholder="${esc(t('username'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
                    <input id="s1-email" type="email" required placeholder="${esc(t('email'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
                    <input id="s1-pass" type="password" required minlength="8" placeholder="${esc(t('password'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
                    <input id="s1-pass2" type="password" required minlength="8" placeholder="${esc(t('password'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
                    <button class="w-full py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">${esc(t('next'))}</button>
                </form>
            </div></div>`;
        document.getElementById('setup1-form').addEventListener('submit', async (e) => {
            e.preventDefault();
            try {
                const res = await api('/api/setup', { method: 'POST', body: {
                    step: '1',
                    username: document.getElementById('s1-user').value.trim(),
                    email: document.getElementById('s1-email').value.trim(),
                    password: document.getElementById('s1-pass').value,
                    password_confirm: document.getElementById('s1-pass2').value,
                }});
                pb.authStore.save(res.token, res.user);
                renderSetup(2);
            } catch (err) { renderSetup(1, err.message); }
        });
        return;
    }
    app.innerHTML = `<div class="min-h-screen flex items-center justify-center px-4">
        <div class="w-full max-w-md">
            <h1 class="text-2xl font-serif tracking-widest uppercase text-center mb-6">WatchLog · Setup</h1>
            ${error ? `<div class="border border-red-400 text-red-600 text-xs p-3 mb-4">${esc(error)}</div>` : ''}
            <form id="setup2-form" class="space-y-3">
                <label class="block text-xs uppercase tracking-widest text-wl-gray">${esc(t('tmdb_key'))}<input id="s2-tmdb" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm"></label>
                <label class="block text-xs uppercase tracking-widest text-wl-gray">${esc(t('smtp_url'))}<input id="s2-smtp" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm"></label>
                <label class="block text-xs uppercase tracking-widest text-wl-gray">${esc(t('watchlog_url'))}<input id="s2-url" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm"></label>
                <div class="flex flex-wrap gap-4 text-xs">
                    <label><input id="s2-reg" type="checkbox" checked> ${esc(t('registration'))}</label>
                    <label><input id="s2-pass" type="checkbox" checked> ${esc(t('password_login'))}</label>
                    <label><input id="s2-magic" type="checkbox" checked> ${esc(t('magic_link'))}</label>
                </div>
                <button class="w-full py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">${esc(t('save'))}</button>
            </form>
        </div></div>`;
    document.getElementById('setup2-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        try {
            await api('/api/setup', { method: 'POST', body: {
                step: '2',
                tmdb_key: document.getElementById('s2-tmdb').value.trim(),
                smtp_url: document.getElementById('s2-smtp').value.trim(),
                watchlog_url: document.getElementById('s2-url').value.trim(),
                registration_enabled: document.getElementById('s2-reg').checked,
                password_enabled: document.getElementById('s2-pass').checked,
                magic_link_enabled: document.getElementById('s2-magic').checked,
            }});
            state.status = await api('/api/status');
            state.me = await api('/api/me');
            state.lang = state.me.lang || 'es';
            applyTheme(state.me.theme);
            startRealtime();
            go('#/');
        } catch (err) { renderSetup(2, err.message); }
    });
}

async function renderForgotPassword() {
    app.innerHTML = `<div class="min-h-screen flex items-center justify-center px-4"><div class="w-full max-w-sm">
        <h1 class="text-2xl font-serif tracking-widest uppercase text-center mb-6">${esc(t('forgot_password'))}</h1>
        <div id="fp-msg" class="mb-4 text-xs"></div>
        <form id="fp-form" class="space-y-3">
            <input id="fp-email" type="email" required placeholder="${esc(t('email'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
            <button class="w-full py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">${esc(t('forgot_password'))}</button>
        </form>
        <p class="mt-4 text-center"><a href="#/" class="text-[10px] uppercase tracking-widest text-wl-gray">← ${esc(t('login'))}</a></p>
    </div></div>`;
    document.getElementById('fp-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        const email = document.getElementById('fp-email').value.trim();
        try {
            await pb.collection('users').requestPasswordReset(email);
            document.getElementById('fp-msg').innerHTML = `<div class="border border-wl-border p-3">${esc(t('saved'))}</div>`;
        } catch (err) {
            document.getElementById('fp-msg').innerHTML = `<div class="border border-red-400 text-red-600 p-3">${esc(pbError(err))}</div>`;
        }
    });
}

async function renderResetPassword() {
    const token = state.route.query.token || '';
    app.innerHTML = `<div class="min-h-screen flex items-center justify-center px-4"><div class="w-full max-w-sm">
        <h1 class="text-2xl font-serif tracking-widest uppercase text-center mb-6">${esc(t('settings'))}</h1>
        <div id="rp-msg" class="mb-4 text-xs"></div>
        <form id="rp-form" class="space-y-3">
            <input id="rp-pass" type="password" required minlength="8" placeholder="${esc(t('password'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
            <input id="rp-pass2" type="password" required minlength="8" placeholder="${esc(t('password'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
            <button class="w-full py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">${esc(t('save'))}</button>
        </form>
    </div></div>`;
    document.getElementById('rp-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        const password = document.getElementById('rp-pass').value;
        const confirm = document.getElementById('rp-pass2').value;
        if (password !== confirm) {
            document.getElementById('rp-msg').innerHTML = `<div class="border border-red-400 text-red-600 p-3">${esc(t('error'))}</div>`;
            return;
        }
        try {
            await pb.collection('users').confirmPasswordReset(token, password, confirm);
            document.getElementById('rp-msg').innerHTML = `<div class="border border-wl-border p-3">${esc(t('saved'))}</div>`;
            setTimeout(() => go('#/'), 1200);
        } catch (err) {
            document.getElementById('rp-msg').innerHTML = `<div class="border border-red-400 text-red-600 p-3">${esc(pbError(err))}</div>`;
        }
    });
}

async function renderMagicLogin() {
    const token = state.route.query.token || '';
    if (token) {
        app.innerHTML = `<div class="min-h-screen flex items-center justify-center p-8">${loadingHtml()}</div>`;
        try {
            const res = await api('/api/auth/magic?token=' + encodeURIComponent(token));
            pb.authStore.save(res.token, res.user);
            state.me = await api('/api/me');
            state.lang = state.me.lang || 'es';
            applyTheme(state.me.theme);
            startRealtime();
            go('#/');
        } catch (err) {
            app.innerHTML = `<div class="min-h-screen flex items-center justify-center px-4"><div class="w-full max-w-sm text-center">
                <div class="border border-red-400 text-red-600 text-xs p-3 mb-4">${esc(err.message)}</div>
                <a href="#/magic-login" class="text-xs uppercase tracking-widest">${esc(t('magic_login'))}</a>
            </div></div>`;
        }
        return;
    }
    app.innerHTML = `<div class="min-h-screen flex items-center justify-center px-4"><div class="w-full max-w-sm">
        <h1 class="text-2xl font-serif tracking-widest uppercase text-center mb-6">${esc(t('magic_login'))}</h1>
        <div id="ml-msg" class="mb-4 text-xs"></div>
        <form id="ml-form" class="space-y-3">
            <input id="ml-user" required placeholder="${esc(t('username'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
            <button class="w-full py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">${esc(t('magic_login'))}</button>
        </form>
        <p class="mt-4 text-center"><a href="#/" class="text-[10px] uppercase tracking-widest text-wl-gray">← ${esc(t('login'))}</a></p>
    </div></div>`;
    document.getElementById('ml-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        try {
            await api('/api/magic-login', { method: 'POST', body: { username: document.getElementById('ml-user').value.trim() } });
            document.getElementById('ml-msg').innerHTML = `<div class="border border-wl-border p-3">${esc(t('saved'))}</div>`;
        } catch (err) {
            document.getElementById('ml-msg').innerHTML = `<div class="border border-red-400 text-red-600 p-3">${esc(err.message)}</div>`;
        }
    });
}

async function renderInvite() {
    const token = state.route.query.token || '';
    app.innerHTML = `<div class="min-h-screen flex items-center justify-center p-8">${loadingHtml()}</div>`;
    let email = '';
    try {
        const info = await api('/api/invite?token=' + encodeURIComponent(token));
        email = info.email || '';
    } catch (err) {
        app.innerHTML = `<div class="min-h-screen flex items-center justify-center px-4"><div class="w-full max-w-sm text-center"><div class="border border-red-400 text-red-600 text-xs p-3">${esc(err.message)}</div></div></div>`;
        return;
    }
    app.innerHTML = `<div class="min-h-screen flex items-center justify-center px-4"><div class="w-full max-w-sm">
        <h1 class="text-2xl font-serif tracking-widest uppercase text-center mb-2">WatchLog</h1>
        <p class="text-xs text-center text-wl-gray mb-6">${esc(email)}</p>
        <div id="inv-msg" class="mb-4 text-xs"></div>
        <form id="inv-form" class="space-y-3">
            <input id="inv-user" required placeholder="${esc(t('username'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
            <input id="inv-pass" type="password" placeholder="${esc(t('password'))}" class="w-full border border-wl-border px-3 py-2 text-sm">
            <button class="w-full py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">${esc(t('register'))}</button>
        </form>
    </div></div>`;
    document.getElementById('inv-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        try {
            const res = await api('/api/invite', { method: 'POST', body: {
                token, username: document.getElementById('inv-user').value.trim(), password: document.getElementById('inv-pass').value,
            }});
            pb.authStore.save(res.token, res.user);
            state.me = await api('/api/me');
            state.lang = state.me.lang || 'es';
            applyTheme(state.me.theme);
            startRealtime();
            go('#/');
        } catch (err) {
            document.getElementById('inv-msg').innerHTML = `<div class="border border-red-400 text-red-600 p-3">${esc(err.message)}</div>`;
        }
    });
}

async function renderRoute() {
    stopCWObserver();
    if (!state.status || !state.status.setup_complete) {
        renderSetup(1);
        return;
    }
    const p = state.route.path;
    const publicPaths = ['/forgot-password', '/reset-password', '/magic-login', '/invite'];
    if (publicPaths.includes(p)) {
        if (p === '/forgot-password') return await renderForgotPassword();
        if (p === '/reset-password') return await renderResetPassword();
        if (p === '/magic-login') return await renderMagicLogin();
        if (p === '/invite') return await renderInvite();
    }
    if (!pb.authStore.isValid || !state.me) {
        if (pb.authStore.isValid) {
            try {
                state.me = await api('/api/me');
                state.lang = state.me.lang || state.lang;
                applyTheme(state.me.theme);
            } catch {
                pb.authStore.clear();
                state.me = null;
            }
        }
        if (!state.me) {
            renderAuth();
            return;
        }
    }
    app.innerHTML = shellHtml(loadingHtml());
    try {
        if (p === '/' || p === '') return await renderDashboard();
        if (p === '/shows') return await renderShows();
        if (p.startsWith('/shows/')) return await renderShowDetail(p.split('/')[2]);
        if (p === '/movies') return await renderMovies();
        if (p.startsWith('/movies/')) return await renderMovieDetail(p.split('/')[2]);
        if (p === '/timeline') return await renderTimeline();
        if (p === '/stats') return await renderStats();
        if (p === '/calendar') return await renderCalendar();
        if (p === '/upcoming') return await renderUpcoming();
        if (p === '/search') return await renderSearch();
        if (p === '/settings') return await renderSettings();
        if (p === '/admin') return await renderAdmin();
        if (p === '/import') return await renderImportTVTime();
        if (p === '/import/history') return await renderImportHistory();
        if (p.startsWith('/import/history/')) return await renderHistoryBatch(p.split('/')[3]);
        return await renderDashboard();
    } catch (err) {
        if (!state.me && pb.authStore.token === '') {
            renderAuth();
        } else {
            setPage(errorHtml(err));
        }
    }
}

// ---------------- Dashboard ----------------

function cwItemHtml(item) {
    const poster = item.still_url || item.poster_url || '';
    const title = fmtName(item, state.lang) || item.show_name;
    const epName = state.lang === 'en' && item.ep_name_en ? item.ep_name_en : (item.ep_name || `S${String(item.season_number).padStart(2, '0')}E${String(item.episode_number).padStart(2, '0')}`);
    const overview = state.lang === 'en' && item.ep_overview_en ? item.ep_overview_en : item.ep_overview;
    return `
    <div class="border border-wl-border" id="cw-${esc(item.show_id)}">
        <div class="grid grid-cols-1 md:grid-cols-[200px_1fr]">
            ${poster ? `<div class="aspect-video md:aspect-auto md:h-full bg-wl-light overflow-hidden"><img src="${esc(imgUrl(poster))}" class="w-full h-full object-cover" alt=""></div>` : `<div class="aspect-video md:h-full bg-wl-light"></div>`}
            <div class="p-5 flex flex-col justify-between">
                <div>
                    <a href="#/shows/${esc(item.show_id)}" class="text-xs uppercase tracking-widest text-wl-gray hover:text-black">${esc(title)}</a>
                    <h3 class="mt-2 text-lg font-serif">S${String(item.season_number).padStart(2, '0')}E${String(item.episode_number).padStart(2, '0')} — ${esc(epName)}</h3>
                    ${overview ? `<p class="mt-2 text-sm text-wl-dark leading-relaxed line-clamp-3">${esc(overview)}</p>` : ''}
                </div>
                <div class="mt-4 flex items-center gap-3">
                    <button onclick="window.wl.markEpisode('${esc(item.show_id)}', ${item.season_number}, ${item.episode_number}, this)" class="px-5 py-2 text-xs uppercase tracking-widest border border-wl-border hover:bg-black hover:text-white transition-colors">${esc(t('mark_watched'))}</button>
                    ${item.days_since_last > 10 ? `<button onclick="window.wl.snooze('${esc(item.show_id)}')" class="px-4 py-2 text-xs uppercase tracking-widest text-wl-gray hover:text-black">${esc(t('snooze'))}</button>` : ''}
                </div>
            </div>
        </div>
    </div>`;
}

async function getDashboardStats() {
    const uid = String(state.me.id);
    try {
        return await pb.collection('dashboard_stats').getFirstListItem(`user_id = "${uid}"`);
    } catch {
        return { total_shows: 0, followed_shows: 0, total_episodes: 0, total_movies: 0, total_runtime: 0 };
    }
}

let cwObserver = null;
let cwHasMore = false;
let cwLoading = false;
let cwSeen = new Set();

function stopCWObserver() {
    if (cwObserver) {
        cwObserver.disconnect();
        cwObserver = null;
    }
    cwHasMore = false;
    cwLoading = false;
}

function setupCWObserver() {
    if (cwObserver) {
        cwObserver.disconnect();
        cwObserver = null;
    }
    const sentinel = document.getElementById('cw-sentinel');
    if (!sentinel || !cwHasMore) return;
    cwObserver = new IntersectionObserver((entries) => {
        if (entries.some(e => e.isIntersecting)) {
            window.wl.loadMoreCW(state.dashPage + 1);
        }
    }, { rootMargin: '400px 0px' });
    cwObserver.observe(sentinel);
}

async function renderDashboard(page = 1) {
    stopCWObserver();
    state.dashPage = page;
    const [data, stats] = await Promise.all([api(`/api/continue-watching/json?page=${page}`), getDashboardStats()]);
    const ns = data.new_seasons || [];
    const items = data.items || [];
    cwSeen = new Set(items.map(item => String(item.show_id)));
    cwHasMore = !!data.has_more;
    let html = '';
    if (ns.length) {
        html += `<section class="mb-10"><h2 class="text-xs uppercase tracking-widest text-wl-gray mb-4">${esc(t('new_seasons'))}</h2>
        <div class="flex gap-3 overflow-x-auto pb-3">${ns.map(item => `
            <a href="#/shows/${esc(item.show_id)}" class="flex-none w-32">
                <div class="aspect-[2/3] bg-wl-light overflow-hidden mb-1.5">${item.poster_url ? `<img src="${esc(imgUrl(item.poster_url))}" class="w-full h-full object-cover" alt="">` : ''}</div>
                <h3 class="text-xs leading-tight truncate">${esc(fmtName(item, state.lang) || item.show_name)}</h3>
                <p class="text-[10px] text-wl-gray mt-0.5">S${String(item.season_number).padStart(2, '0')} — ${esc(t('new_seasons'))}</p>
            </a>`).join('')}</div></section>`;
    }
    html += `<section class="mb-10">
        <div class="grid grid-cols-2 sm:grid-cols-4 gap-4 mb-8">
            <a href="#/shows" class="border border-wl-border p-4"><div class="text-[10px] uppercase tracking-widest text-wl-gray">${esc(t('total_shows'))}</div><div class="text-2xl font-serif mt-1">${stats.total_shows}</div></a>
            <a href="#/shows" class="border border-wl-border p-4"><div class="text-[10px] uppercase tracking-widest text-wl-gray">${esc(t('followed'))}</div><div class="text-2xl font-serif mt-1">${stats.followed_shows}</div></a>
            <a href="#/stats" class="border border-wl-border p-4"><div class="text-[10px] uppercase tracking-widest text-wl-gray">${esc(t('total_episodes'))}</div><div class="text-2xl font-serif mt-1">${stats.total_episodes}</div></a>
            <a href="#/movies" class="border border-wl-border p-4"><div class="text-[10px] uppercase tracking-widest text-wl-gray">${esc(t('total_movies'))}</div><div class="text-2xl font-serif mt-1">${stats.total_movies}</div></a>
        </div>
        <h2 class="text-xs uppercase tracking-widest text-wl-gray mb-6">${esc(t('continue_watching'))}</h2>
        <div id="cw-list" class="space-y-6">${items.map(cwItemHtml).join('')}</div>
        ${cwHasMore ? `<div id="cw-sentinel" class="py-6 text-center text-xs uppercase tracking-widest text-wl-gray"></div>` : ''}
        ${items.length === 0 ? `<p class="text-sm text-wl-gray">${esc(t('no_activity'))}</p>` : ''}
    </section>`;
    setPage(html);
    setupCWObserver();
}

// ---------------- Shows ----------------

async function renderShows() {
    const uid = String(state.me.id);
    const filter = state.route.query.filter || 'all';
    const sort = state.route.query.sort || 'recent';
    let clauses = [`user_id = "${uid}"`, 'is_followed = true'];
    if (filter === 'favorites') clauses.push('is_favorited = true');
    else if (filter === 'archived') clauses.push('is_archived = true');
    else clauses.push('is_archived = false');
    let records = [];
    try {
        records = await pb.collection('user_shows').getFullList({ filter: clauses.join(' && '), expand: 'show_id', sort: sort === 'episodes' ? '-episodes_seen' : '-updated_at' });
    } catch {
        records = await pb.collection('user_shows').getFullList({ filter: `user_id = "${uid}"`, expand: 'show_id', sort: '-updated_at' });
        records = records.filter(r => filter === 'archived' ? r.is_archived : (!r.is_archived && (filter !== 'favorites' || r.is_favorited)));
    }
    if (sort === 'name') {
        records.sort((a, b) => {
            const sa = a.expand && a.expand.show_id ? a.expand.show_id : {};
            const sb = b.expand && b.expand.show_id ? b.expand.show_id : {};
            return (fmtName(sa) || '').localeCompare(fmtName(sb) || '');
        });
    }
    const tabs = ['all', 'favorites', 'archived'].map(f => `<a href="#/shows?filter=${f}" class="px-3 py-1.5 text-xs uppercase tracking-widest border ${filter === f ? 'bg-black text-white border-black' : 'border-wl-border'}">${esc(t(f === 'all' ? 'all' : f === 'favorites' ? 'favorites' : 'archived'))}</a>`).join('');
    const cards = records.map(us => {
        const s = us.expand && us.expand.show_id ? us.expand.show_id : {};
        return `<a href="#/shows/${esc(us.show_id)}" class="group">
            <div class="aspect-[2/3] bg-wl-light overflow-hidden mb-2">${s.poster_url ? `<img src="${esc(imgUrl(s.poster_url))}" class="w-full h-full object-cover group-hover:scale-105 transition-transform duration-500" alt="">` : ''}</div>
            <h3 class="text-sm leading-tight truncate">${esc(fmtName(s) || s.name || '')}</h3>
            <p class="text-[10px] uppercase tracking-widest text-wl-gray mt-1">${us.episodes_seen || 0} ${esc(t('episodes_seen'))}${us.is_favorited ? ' · ★' : ''}${us.is_archived ? ' · ' + esc(t('archived')) : ''}</p>
        </a>`;
    }).join('');
    setPage(`
        <div class="flex flex-wrap items-center justify-between gap-3 mb-6">
            <div class="flex gap-2">${tabs}</div>
            <div class="flex gap-2">
                <a href="#/shows?filter=${filter}&sort=name" class="px-3 py-1.5 text-xs uppercase tracking-widest border ${sort === 'name' ? 'bg-black text-white border-black' : 'border-wl-border'}">A-Z</a>
                <a href="#/shows?filter=${filter}&sort=recent" class="px-3 py-1.5 text-xs uppercase tracking-widest border ${sort !== 'name' ? 'bg-black text-white border-black' : 'border-wl-border'}">${esc(t('timeline'))}</a>
            </div>
        </div>
        ${records.length ? `<div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 gap-5">${cards}</div>` : `<p class="text-sm text-wl-gray">${esc(t('no_shows'))}</p>`}
    `);
}

function providersHtml(providers) {
    if (!providers || !providers.length) return '';
    return `<div class="mt-6"><h3 class="text-xs uppercase tracking-widest text-wl-gray mb-2">${esc(t('available_on'))}</h3>
    <div class="flex flex-wrap gap-3">${providers.map(p => `<div class="flex items-center gap-2 border border-wl-border px-2 py-1.5">${p.logo_path ? `<img src="${esc(imgUrl('https://image.tmdb.org/t/p/w45' + p.logo_path))}" class="h-5 w-5 object-contain" alt="">` : ''}<span class="text-xs">${esc(p.name)}</span></div>`).join('')}</div></div>`;
}

async function loadProviders(mediaType, tmdbId) {
    if (!tmdbId) return [];
    try {
        const region = state.me.region || 'ES';
        const list = await pb.collection('provider_cache').getFullList({ filter: `media_type = "${mediaType}" && tmdb_id = ${Number(tmdbId)} && region = "${region}"` });
        if (!list.length) return [];
        try { return JSON.parse(list[0].providers || '[]'); } catch { return []; }
    } catch { return []; }
}

async function renderShowDetail(showId) {
    const uid = String(state.me.id);
    const [show, userShows, episodes, seasons, details] = await Promise.all([
        pb.collection('shows').getOne(showId),
        pb.collection('user_shows').getFullList({ filter: `user_id = "${uid}" && show_id = "${showId}"` }),
        pb.collection('episodes').getFullList({ filter: `user_id = "${uid}" && show_id = "${showId}"`, sort: 'season_number,episode_number' }),
        pb.collection('season_episodes').getFullList({ filter: `show_id = "${showId}"`, sort: 'season_number' }),
        pb.collection('episode_details').getFullList({ filter: `show_id = "${showId}"`, sort: 'season_number,episode_number' }),
    ]);
    const us = userShows[0] || null;
    const providers = await loadProviders('tv', show.tmdb_id);
    const epMap = new Map();
    for (const e of episodes) epMap.set(`${e.season_number}-${e.episode_number}`, e);
    const detMap = new Map();
    for (const d of details) detMap.set(`${d.season_number}-${d.episode_number}`, d);
    let seasonList = seasons.map(s => ({ season: s.season_number, count: s.episode_count }));
    if (!seasonList.length) {
        const maxByDetails = new Map();
        for (const d of details) {
            if (d.season_number > 0) maxByDetails.set(d.season_number, Math.max(maxByDetails.get(d.season_number) || 0, d.episode_number));
        }
        seasonList = [...maxByDetails.entries()].sort((a, b) => a[0] - b[0]).map(([season, count]) => ({ season, count }));
    }
    let seasonsHtml = '';
    if (!seasonList.length) {
        seasonsHtml = `<p class="text-sm text-wl-gray">${esc(t('no_activity'))}</p>`;
    } else {
        seasonsHtml = seasonList.map(({ season, count }) => {
            const epsHtml = [];
            for (let ep = 1; ep <= count; ep++) {
                const rec = epMap.get(`${season}-${ep}`);
                const det = detMap.get(`${season}-${ep}`);
                const watched = !!rec;
                const name = det ? (state.lang === 'en' && det.name_en ? det.name_en : det.name) : `S${String(season).padStart(2, '0')}E${String(ep).padStart(2, '0')}`;
                const overview = det ? (state.lang === 'en' && det.overview_en ? det.overview_en : det.overview) : '';
                epsHtml.push(`<div class="border border-wl-border p-3 flex gap-3 items-start">
                    <button onclick="window.wl.toggleEpisode('${esc(show.id)}', ${season}, ${ep}, ${watched ? 'true' : 'false'}, ${rec ? `'${esc(rec.id)}'` : 'null'})" class="mt-0.5 w-6 h-6 shrink-0 border ${watched ? 'bg-black text-white border-black' : 'border-wl-border'} text-xs">${watched ? '✓' : ''}</button>
                    <div class="min-w-0">
                        <div class="text-xs uppercase tracking-widest text-wl-gray">S${String(season).padStart(2, '0')}E${String(ep).padStart(2, '0')} ${det && det.air_date ? `· ${esc(det.air_date)}` : ''}</div>
                        <div class="text-sm font-medium mt-0.5">${esc(name)}</div>
                        ${overview ? `<p class="text-xs text-wl-gray mt-1 line-clamp-3">${esc(overview)}</p>` : ''}
                    </div>
                </div>`);
            }
            return `<section class="mb-8">
                <div class="flex items-center justify-between mb-3">
                    <h2 class="text-xs uppercase tracking-widest text-wl-gray">${esc(t('season'))} ${season}</h2>
                    <div class="flex gap-2">
                        <button onclick="window.wl.markSeason('${esc(show.id)}', ${season}, ${count}, true)" class="px-3 py-1.5 text-[10px] uppercase tracking-widest border border-wl-border hover:border-black">${esc(t('mark_season'))}</button>
                        <button onclick="window.wl.markSeason('${esc(show.id)}', ${season}, ${count}, false)" class="px-3 py-1.5 text-[10px] uppercase tracking-widest border border-wl-border hover:border-black">${esc(t('unmark_season'))}</button>
                    </div>
                </div>
                <div class="grid grid-cols-1 md:grid-cols-2 gap-2">${epsHtml.join('')}</div>
            </section>`;
        }).join('');
    }
    setPage(`
        <div class="grid grid-cols-1 md:grid-cols-[220px_1fr] gap-8 mb-10">
            <div class="aspect-[2/3] bg-wl-light overflow-hidden">${show.poster_url ? `<img src="${esc(imgUrl(show.poster_url))}" class="w-full h-full object-cover" alt="">` : ''}</div>
            <div>
                <h1 class="text-3xl font-serif">${esc(fmtName(show) || show.name)}</h1>
                <p class="text-xs uppercase tracking-widest text-wl-gray mt-2">${esc(show.status || '')}${show.total_seasons ? ` · ${show.total_seasons} ${esc(t('season'))}` : ''}${show.genres ? ` · ${esc(show.genres)}` : ''}</p>
                <p class="mt-4 text-sm leading-relaxed text-wl-dark">${esc(state.lang === 'en' && show.overview_en ? show.overview_en : (show.overview || t('no_description')))}</p>
                <div class="mt-5 flex flex-wrap gap-2">
                    ${us ? `
                        <button onclick="window.wl.toggleShowFlag('${esc(us.id)}', 'is_favorited', ${us.is_favorited ? 'true' : 'false'})" class="px-3 py-1.5 text-xs uppercase tracking-widest border ${us.is_favorited ? 'bg-black text-white border-black' : 'border-wl-border'}">${us.is_favorited ? '★' : '☆'} ${esc(t('favorites'))}</button>
                        <button onclick="window.wl.toggleShowFlag('${esc(us.id)}', 'is_archived', ${us.is_archived ? 'true' : 'false'})" class="px-3 py-1.5 text-xs uppercase tracking-widest border ${us.is_archived ? 'bg-black text-white border-black' : 'border-wl-border'}">${esc(t('archived'))}</button>
                    ` : `<button onclick="window.wl.followShow('${esc(show.id)}')" class="px-3 py-1.5 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">+ ${esc(t('shows'))}</button>`}
                    ${show.tmdb_id ? `<button onclick="window.wl.fetchShowTMDB('${esc(show.id)}')" class="px-3 py-1.5 text-xs uppercase tracking-widest border border-wl-border hover:border-black">${esc(t('refresh_metadata'))}</button>` : ''}
                    <button onclick="window.wl.fillAired('${esc(show.id)}')" class="px-3 py-1.5 text-xs uppercase tracking-widest border border-wl-border hover:border-black">${esc(t('fill_aired'))}</button>
                </div>
                ${providersHtml(providers)}
            </div>
        </div>
        ${seasonsHtml}
    `);
}

// ---------------- Movies ----------------

async function renderMovies() {
    const uid = String(state.me.id);
    const records = await pb.collection('user_movies').getFullList({ filter: `user_id = "${uid}"`, expand: 'movie_id', sort: '-watched_at' });
    const watched = records.filter(r => r.watched_at && r.watched_at !== '');
    const pending = records.filter(r => !r.watched_at || r.watched_at === '');
    const card = (um, watchedFlag) => {
        const m = um.expand && um.expand.movie_id ? um.expand.movie_id : {};
        return `<a href="#/movies/${esc(um.movie_id)}" class="group">
            <div class="aspect-[2/3] bg-wl-light overflow-hidden mb-2">${m.poster_url ? `<img src="${esc(imgUrl(m.poster_url))}" class="w-full h-full object-cover group-hover:scale-105 transition-transform duration-500" alt="">` : ''}</div>
            <h3 class="text-sm leading-tight truncate">${esc(fmtName(m) || m.name || '')}</h3>
            <p class="text-[10px] uppercase tracking-widest text-wl-gray mt-1">${watchedFlag ? esc(fmtDate(um.watched_at)) : esc(t('watchlist'))}</p>
        </a>`;
    };
    setPage(`
        <section class="mb-10">
            <h2 class="text-xs uppercase tracking-widest text-wl-gray mb-4">${esc(t('watchlist'))}</h2>
            ${pending.length ? `<div class="flex gap-4 overflow-x-auto pb-3">${pending.map(r => `<div class="flex-none w-36">${card(r, false)}</div>`).join('')}</div>` : `<p class="text-sm text-wl-gray">${esc(t('no_movies'))}</p>`}
        </section>
        <section>
            <h2 class="text-xs uppercase tracking-widest text-wl-gray mb-4">${esc(t('watched'))} (${watched.length})</h2>
            ${watched.length ? `<div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 gap-5">${watched.map(r => card(r, true)).join('')}</div>` : `<p class="text-sm text-wl-gray">${esc(t('no_movies'))}</p>`}
        </section>
    `);
}

async function renderMovieDetail(movieId) {
    const uid = String(state.me.id);
    const [movie, userMovies] = await Promise.all([
        pb.collection('movies').getOne(movieId),
        pb.collection('user_movies').getFullList({ filter: `user_id = "${uid}" && movie_id = "${movieId}"` }),
    ]);
    const um = userMovies[0] || null;
    const watched = !!(um && um.watched_at && um.watched_at !== '');
    const providers = await loadProviders('movie', movie.tmdb_id);
    setPage(`
        <div class="grid grid-cols-1 md:grid-cols-[220px_1fr] gap-8">
            <div class="aspect-[2/3] bg-wl-light overflow-hidden">${movie.poster_url ? `<img src="${esc(imgUrl(movie.poster_url))}" class="w-full h-full object-cover" alt="">` : ''}</div>
            <div>
                <h1 class="text-3xl font-serif">${esc(fmtName(movie) || movie.name)}</h1>
                <p class="text-xs uppercase tracking-widest text-wl-gray mt-2">${esc(movie.release_date || '')}${movie.runtime ? ` · ${fmtRuntime(movie.runtime)}` : ''}${movie.genres ? ` · ${esc(movie.genres)}` : ''}</p>
                <p class="mt-4 text-sm leading-relaxed text-wl-dark">${esc(state.lang === 'en' && movie.overview_en ? movie.overview_en : (movie.overview || t('no_description')))}</p>
                <div class="mt-6 flex flex-wrap items-center gap-3">
                    ${um ? `
                        <button onclick="window.wl.toggleMovieWatched('${esc(um.id)}', ${watched ? 'true' : 'false'})" class="px-4 py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">${watched ? esc(t('mark_unwatched')) : esc(t('mark_movie_watched'))}</button>
                        <label class="text-[10px] uppercase tracking-widest text-wl-gray">${esc(t('watched_on'))}
                            <input type="datetime-local" id="movie-date" value="${esc(fmtDT(um.watched_at))}" class="ml-2 border border-wl-border px-2 py-1 text-xs">
                        </label>
                        <button onclick="window.wl.setMovieDate('${esc(um.id)}')" class="px-3 py-1.5 text-xs uppercase tracking-widest border border-wl-border hover:border-black">${esc(t('save'))}</button>
                    ` : `
                        <button onclick="window.wl.addMovieWatched('${esc(movie.id)}', true)" class="px-4 py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">${esc(t('mark_movie_watched'))}</button>
                        <button onclick="window.wl.addMovieWatched('${esc(movie.id)}', false)" class="px-4 py-2 text-xs uppercase tracking-widest border border-wl-border hover:border-black">${esc(t('add_watchlist'))}</button>
                    `}
                </div>
                ${providersHtml(providers)}
            </div>
        </div>
    `);
}

// ---------------- Timeline / Stats / Calendar / Upcoming ----------------

async function renderTimeline() {
    const before = state.route.query.before || '';
    const uid = String(state.me.id);
    let items = [];
    try {
        const filter = `user_id = "${uid}"` + (before ? ` && date < "${before}"` : '');
        const all = await pb.collection('timeline_items').getFullList({ filter, sort: '-date,-id' });
        items = all.slice(0, 200);
    } catch {
        const data = await api('/api/timeline/json?limit=200' + (before ? `&before=${encodeURIComponent(before)}` : ''));
        items = data.items || [];
    }
    const groups = [];
    for (const it of items) {
        let g = groups[groups.length - 1];
        if (!g || g.date !== it.date) { g = { date: it.date, items: [] }; groups.push(g); }
        g.items.push(it);
    }
    const html = groups.map(g => `
        <div class="grid grid-cols-[80px_1fr] gap-4 mb-6">
            <div class="text-xs uppercase tracking-widest text-wl-gray pt-1">${esc(g.date)}</div>
            <div class="border-l border-wl-border pl-4 space-y-2">
                ${g.items.map(it => {
                    const name = fmtName(it, state.lang) || it.show_name;
                    const link = it.type === 'movie' ? `#/movies/${esc(it.show_id)}` : `#/shows/${esc(it.show_id)}`;
                    const ep = it.type === 'episode' ? `S${String(it.season_number).padStart(2, '0')}E${String(it.episode_number).padStart(2, '0')}${it.ep_name ? ' — ' + (state.lang === 'en' && it.ep_name_en ? it.ep_name_en : it.ep_name) : ''}` : '';
                    return `<a href="${link}" class="block text-sm hover:underline"><span class="text-xs uppercase tracking-widest text-wl-gray mr-2">${it.type === 'movie' ? '🎬' : 'TV'}</span>${esc(name)} ${esc(ep)}</a>`;
                }).join('')}
            </div>
        </div>`).join('');
    setPage(`<h1 class="text-2xl font-serif mb-6">${esc(t('timeline'))}</h1>${groups.length ? html : `<p class="text-sm text-wl-gray">${esc(t('no_activity'))}</p>`}
    ${groups.length >= 100 ? `<div class="text-center mt-6"><a href="#/timeline?before=${esc(groups[groups.length - 1].date)}" class="px-4 py-2 text-xs uppercase tracking-widest border border-wl-border">${esc(t('load_more'))}</a></div>` : ''}`);
}

async function renderStats() {
    const uid = String(state.me.id);
    const stats = await getDashboardStats();
    let history = [];
    try {
        history = await pb.collection('watch_stats').getFullList({ filter: `user_id = "${uid}"`, sort: 'period' });
    } catch {
        history = [];
    }
    const max = Math.max(1, ...history.map(h => h.count || 0));
    const rows = history.map(h => {
        const month = String(h.period || '').replace(/^month-/, '');
        const pct = Math.round(((h.count || 0) / max) * 100);
        return `<a href="#/calendar?month=${esc(month)}" class="grid grid-cols-[90px_1fr_60px_80px] gap-3 items-center py-1.5 hover:bg-wl-light">
            <span class="text-xs uppercase tracking-widest text-wl-gray">${esc(month)}</span>
            <div class="h-2 bg-wl-light"><div class="h-2 bg-black dark:bg-wl-light" style="width:${pct}%"></div></div>
            <span class="text-xs text-right">${h.count || 0}</span>
            <span class="text-xs text-right text-wl-gray">${fmtRuntime(h.runtime || 0)}</span>
        </a>`;
    }).join('');
    setPage(`
        <h1 class="text-2xl font-serif mb-6">${esc(t('stats'))}</h1>
        <div class="grid grid-cols-2 sm:grid-cols-5 gap-4 mb-10">
            <div class="border border-wl-border p-4"><div class="text-[10px] uppercase tracking-widest text-wl-gray">${esc(t('total_shows'))}</div><div class="text-2xl font-serif mt-1">${stats.total_shows}</div></div>
            <div class="border border-wl-border p-4"><div class="text-[10px] uppercase tracking-widest text-wl-gray">${esc(t('followed'))}</div><div class="text-2xl font-serif mt-1">${stats.followed_shows}</div></div>
            <div class="border border-wl-border p-4"><div class="text-[10px] uppercase tracking-widest text-wl-gray">${esc(t('total_episodes'))}</div><div class="text-2xl font-serif mt-1">${stats.total_episodes}</div></div>
            <div class="border border-wl-border p-4"><div class="text-[10px] uppercase tracking-widest text-wl-gray">${esc(t('total_movies'))}</div><div class="text-2xl font-serif mt-1">${stats.total_movies}</div></div>
            <div class="border border-wl-border p-4"><div class="text-[10px] uppercase tracking-widest text-wl-gray">${esc(t('total_runtime'))}</div><div class="text-2xl font-serif mt-1">${fmtRuntime(stats.total_runtime)}</div></div>
        </div>
        <h2 class="text-xs uppercase tracking-widest text-wl-gray mb-4">${esc(t('activity'))}</h2>
        ${history.length ? rows : `<p class="text-sm text-wl-gray">${esc(t('no_activity'))}</p>`}
    `);
}

async function renderCalendar() {
    let month = state.route.query.month || '';
    if (!month) {
        const now = new Date();
        month = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`;
    }
    const [y, m] = month.split('-').map(Number);
    const first = new Date(y, m - 1, 1);
    const next = new Date(y, m, 1);
    const last = new Date(next.getTime() - 86400000);
    const start = localDate(first);
    const end = localDate(last);
    let items = [];
    try {
        items = await pb.collection('timeline_items').getFullList({
            filter: `user_id = "${String(state.me.id)}" && date >= "${start}" && date <= "${end}"`,
            sort: 'date,id',
        });
    } catch {
        const data = await api('/api/calendar/json?month=' + encodeURIComponent(month));
        items = data.items || [];
    }
    const data = {
        month,
        prev: `${new Date(y, m - 2, 1).getFullYear()}-${String(new Date(y, m - 2, 1).getMonth() + 1).padStart(2, '0')}`,
        next: `${next.getFullYear()}-${String(next.getMonth() + 1).padStart(2, '0')}`,
    };
    const byDay = {};
    for (const it of items) {
        (byDay[it.date] = byDay[it.date] || []).push(it);
    }
    const offset = (first.getDay() + 6) % 7;
    const days = [];
    for (let i = offset; i > 0; i--) {
        const d = new Date(y, m - 1, 1 - i);
        days.push({ date: localDate(d), day: d.getDate(), inMonth: false });
    }
    for (let d = new Date(first); d < next; d.setDate(d.getDate() + 1)) {
        const ds = localDate(d);
        days.push({ date: ds, day: d.getDate(), inMonth: true, items: byDay[ds] || [] });
    }
    while (days.length % 7 !== 0) {
        const last = new Date(days[days.length - 1].date + 'T00:00:00');
        last.setDate(last.getDate() + 1);
        days.push({ date: localDate(last), day: last.getDate(), inMonth: false });
    }
    const cells = days.map(d => {
        const items = d.items || [];
        return `<div class="min-h-24 border border-wl-border p-1.5 ${d.inMonth ? '' : 'opacity-40'}">
            <div class="text-[10px] text-wl-gray mb-1">${d.day}</div>
            ${items.map(it => {
                const itemId = it.show_id || it.id;
                const link = it.type === 'movie' ? `#/movies/${esc(itemId)}` : `#/shows/${esc(itemId)}`;
                const name = fmtName(it, state.lang) || it.show_name;
                return `<a href="${link}" class="block text-[10px] leading-tight truncate hover:underline">${esc(name)}${it.type === 'episode' ? ` S${String(it.season_number).padStart(2, '0')}E${String(it.episode_number).padStart(2, '0')}` : ''}</a>`;
            }).join('')}
        </div>`;
    }).join('');
    setPage(`
        <div class="flex items-center justify-between mb-6">
            <a href="#/calendar?month=${esc(data.prev)}" class="px-3 py-1.5 text-xs uppercase tracking-widest border border-wl-border">← ${esc(t('prev'))}</a>
            <h1 class="text-xl font-serif">${esc(data.month)}</h1>
            <a href="#/calendar?month=${esc(data.next)}" class="px-3 py-1.5 text-xs uppercase tracking-widest border border-wl-border">${esc(t('next'))} →</a>
        </div>
        <div class="grid grid-cols-7 gap-1">${cells}</div>
    `);
}

function localDate(d) {
    const pad = (n) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

async function renderUpcoming() {
    let items = [];
    try {
        items = await pb.collection('upcoming_items').getFullList({
            filter: `user_id = "${String(state.me.id)}"`,
            sort: 'air_date',
        });
    } catch {
        items = await api('/api/upcoming');
    }
    setPage(`<h1 class="text-2xl font-serif mb-6">${esc(t('upcoming'))}</h1>
    ${items.length ? `<div class="space-y-4">${items.map(it => `
        <a href="#/shows/${esc(it.show_id)}" class="block border border-wl-border p-4 grid grid-cols-[60px_1fr_auto] gap-4 items-center hover:border-black">
            <div class="aspect-[2/3] bg-wl-light overflow-hidden">${it.poster_url ? `<img src="${esc(imgUrl(it.poster_url))}" class="w-full h-full object-cover" alt="">` : ''}</div>
            <div><div class="text-xs uppercase tracking-widest text-wl-gray">${esc(it.show_name)}</div>
            <div class="text-sm mt-1">S${String(it.season_number).padStart(2, '0')}E${String(it.episode_number).padStart(2, '0')} — ${esc(it.episode_name || '')}</div>
            ${it.overview ? `<p class="text-xs text-wl-gray mt-1 line-clamp-2">${esc(it.overview)}</p>` : ''}</div>
            <div class="text-xs uppercase tracking-widest text-wl-gray text-right">${esc(t('air_date'))}<br>${esc(it.air_date)}</div>
        </a>`).join('')}</div>` : `<p class="text-sm text-wl-gray">${esc(t('upcoming_empty'))}</p>`}`);
}

// ---------------- Search ----------------

async function renderSearch() {
    setPage(`<h1 class="text-2xl font-serif mb-6">${esc(t('search'))}</h1>
        <form id="search-form" class="flex gap-2 mb-8">
            <input id="search-q" class="flex-1 border border-wl-border px-3 py-2 text-sm" placeholder="${esc(t('search_placeholder'))}" value="${esc(state.route.query.q || '')}">
            <button class="px-4 py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">${esc(t('search'))}</button>
        </form>
        <div id="search-results"></div>`);
    const form = document.getElementById('search-form');
    const run = async () => {
        const q = document.getElementById('search-q').value.trim();
        if (!q) { document.getElementById('search-results').innerHTML = ''; return; }
        history.replaceState(null, '', `#/search?q=${encodeURIComponent(q)}`);
        document.getElementById('search-results').innerHTML = loadingHtml();
        try {
            const data = await api('/api/tmdb/search?q=' + encodeURIComponent(q));
            const localShows = (data.shows || []).map(s => `<a href="#/shows/${esc(s.id)}" class="block border border-wl-border p-3 hover:border-black"><div class="text-sm">${esc(fmtName(s) || s.name)}</div><div class="text-[10px] uppercase tracking-widest text-wl-gray">${esc(s.status || '')}</div></a>`).join('');
            const localMovies = (data.movies || []).map(m => `<a href="#/movies/${esc(m.id)}" class="block border border-wl-border p-3 hover:border-black"><div class="text-sm">${esc(fmtName(m) || m.name)}</div><div class="text-[10px] uppercase tracking-widest text-wl-gray">${esc(m.release_date || '')}</div></a>`).join('');
            const tmdbShows = (data.tmdb_shows || []).map(s => `<div class="border border-wl-border p-3 flex justify-between gap-3 items-center"><div><div class="text-sm">${esc(s.name || s.original_name || '')}</div><div class="text-[10px] uppercase tracking-widest text-wl-gray">${esc(s.first_air_date || '')}</div></div><button onclick="window.wl.addShow(${s.id}, this)" class="shrink-0 px-3 py-1.5 text-[10px] uppercase tracking-widest border border-wl-border hover:border-black">+ ${esc(t('add_show'))}</button></div>`).join('');
            const tmdbMovies = (data.tmdb_movies || []).map(m => `<div class="border border-wl-border p-3 flex justify-between gap-3 items-center"><div><div class="text-sm">${esc(m.title || '')}</div><div class="text-[10px] uppercase tracking-widest text-wl-gray">${esc(m.release_date || '')}</div></div><button onclick="window.wl.addMovie(${m.id}, this)" class="shrink-0 px-3 py-1.5 text-[10px] uppercase tracking-widest border border-wl-border hover:border-black">+ ${esc(t('add_movie'))}</button></div>`).join('');
            document.getElementById('search-results').innerHTML = `
                ${(localShows || localMovies) ? `<h2 class="text-xs uppercase tracking-widest text-wl-gray mb-3">${esc(t('local_results'))}</h2><div class="grid grid-cols-1 md:grid-cols-2 gap-2 mb-8">${localShows}${localMovies}</div>` : ''}
                ${(tmdbShows || tmdbMovies) ? `<h2 class="text-xs uppercase tracking-widest text-wl-gray mb-3">${esc(t('tmdb_results'))}</h2><div class="grid grid-cols-1 md:grid-cols-2 gap-2">${tmdbShows}${tmdbMovies}</div>` : ''}
                ${data.tmdb_enabled === false ? `<p class="text-xs text-wl-gray mt-4">TMDB no configurado</p>` : ''}
            `;
        } catch (err) {
            document.getElementById('search-results').innerHTML = errorHtml(err);
        }
    };
    form.addEventListener('submit', (e) => { e.preventDefault(); run(); });
    if (state.route.query.q) run();
}

// ---------------- Settings ----------------

async function renderSettings() {
    state.me = await api('/api/me');
    state.lang = state.me.lang || 'es';
    const me = state.me;
    const keys = (me.api_keys || []).map(k => `<tr class="border-b border-wl-border">
        <td class="py-2 text-xs">${esc(k.name)}</td>
        <td class="py-2 text-xs text-wl-gray">${esc(k.scopes)}</td>
        <td class="py-2 text-xs text-wl-gray">${esc(k.created_at ? fmtDate(k.created_at) : '')}</td>
        <td class="py-2 text-right"><button onclick="window.wl.deleteKey('${esc(k.id)}')" class="text-[10px] uppercase tracking-widest text-wl-gray hover:text-black">${esc(t('delete'))}</button></td>
    </tr>`).join('');
    setPage(`
        <h1 class="text-2xl font-serif mb-6">${esc(t('settings'))}</h1>
        <form id="settings-form" class="grid grid-cols-1 md:grid-cols-2 gap-4 max-w-2xl mb-10">
            <label class="text-xs uppercase tracking-widest text-wl-gray">${esc(t('language'))}
                <select id="set-lang" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm">
                    <option value="es" ${me.lang === 'es' ? 'selected' : ''}>Español</option>
                    <option value="en" ${me.lang === 'en' ? 'selected' : ''}>English</option>
                </select>
            </label>
            <label class="text-xs uppercase tracking-widest text-wl-gray">${esc(t('theme'))}
                <select id="set-theme" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm">
                    <option value="system" ${me.theme === 'system' ? 'selected' : ''}>${esc(t('system'))}</option>
                    <option value="light" ${me.theme === 'light' ? 'selected' : ''}>${esc(t('light'))}</option>
                    <option value="dark" ${me.theme === 'dark' ? 'selected' : ''}>${esc(t('dark'))}</option>
                    <option value="ios" ${me.theme === 'ios' ? 'selected' : ''}>${esc(t('ios'))}</option>
                </select>
            </label>
            <label class="text-xs uppercase tracking-widest text-wl-gray">${esc(t('region'))}
                <input id="set-region" maxlength="2" value="${esc(me.region || 'ES')}" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm uppercase">
            </label>
            <label class="text-xs uppercase tracking-widest text-wl-gray">${esc(t('email'))}
                <input id="set-email" type="email" value="${esc(me.email || '')}" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm">
            </label>
            <div class="md:col-span-2"><button class="px-4 py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">${esc(t('save'))}</button></div>
        </form>

        <section class="mb-10 max-w-2xl">
            <h2 class="text-xs uppercase tracking-widest text-wl-gray mb-3">${esc(t('api_keys'))}</h2>
            <table class="w-full mb-4"><tbody>${keys}</tbody></table>
            <form id="key-form" class="flex flex-wrap gap-2 items-center">
                <input id="key-name" placeholder="${esc(t('key_name'))}" class="border border-wl-border px-3 py-1.5 text-xs">
                <label class="text-xs"><input type="checkbox" name="scope" value="read" checked> read</label>
                <label class="text-xs"><input type="checkbox" name="scope" value="mark"> mark</label>
                <label class="text-xs"><input type="checkbox" name="scope" value="write"> write</label>
                <button class="px-3 py-1.5 text-xs uppercase tracking-widest border border-wl-border hover:border-black">${esc(t('create_key'))}</button>
            </form>
            <div id="new-key"></div>
        </section>

        <section class="flex flex-wrap gap-3 text-xs uppercase tracking-widest">
            <a href="#/magic-login" class="px-3 py-2 border border-wl-border hover:border-black">${esc(t('magic_login'))}</a>
            <a href="#/forgot-password" class="px-3 py-2 border border-wl-border hover:border-black">${esc(t('forgot_password'))}</a>
            <a href="#/import" class="px-3 py-2 border border-wl-border hover:border-black">${esc(t('import_tvtime'))}</a>
            <a href="#/import/history" class="px-3 py-2 border border-wl-border hover:border-black">${esc(t('import_history'))}</a>
            <a href="/_/" target="_blank" class="px-3 py-2 border border-wl-border hover:border-black">${esc(t('pocketbase_admin'))} ↗</a>
        </section>
    `);
    document.getElementById('settings-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        try {
            state.me = await api('/api/me', { method: 'POST', body: {
                lang: document.getElementById('set-lang').value,
                theme: document.getElementById('set-theme').value,
                region: document.getElementById('set-region').value,
                email: document.getElementById('set-email').value,
            }});
            state.lang = state.me.lang || state.lang;
            applyTheme(state.me.theme);
            toast(t('saved'));
            renderRoute();
        } catch (err) { toast(err.message); }
    });
    document.getElementById('key-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        const params = new URLSearchParams();
        params.set('key_name', document.getElementById('key-name').value.trim() || 'default');
        for (const cb of document.querySelectorAll('#key-form input[name="scope"]:checked')) params.append('scopes', cb.value);
        try {
            const res = await api('/api/keys', { method: 'POST', body: params });
            document.getElementById('new-key').innerHTML = `<div class="mt-3 border border-wl-border p-3"><p class="text-[10px] uppercase tracking-widest text-wl-gray mb-2">${esc(t('copy_now'))}</p><code class="text-xs break-all select-all">${esc(res.key)}</code></div>`;
            toast(t('saved'));
        } catch (err) { toast(err.message); }
    });
}

// ---------------- Admin ----------------

async function renderAdmin() {
    const data = await api('/api/admin');
    const users = (data.users || []).map(u => `<tr class="border-b border-wl-border">
        <td class="py-2 text-xs">${u.id}</td>
        <td class="py-2 text-xs">${esc(u.username)}</td>
        <td class="py-2 text-xs text-wl-gray">${esc(u.email || '')}</td>
        <td class="py-2 text-xs">${u.shows} / ${u.movies} / ${u.episodes}</td>
        <td class="py-2 text-xs">${u.is_admin ? 'ADMIN ' : ''}${u.blocked ? 'BLOCKED' : ''}</td>
        <td class="py-2 text-right">
            ${(u.id !== 1 && !u.is_admin) ? `<button onclick="window.wl.adminBlock('${esc(u.id)}')" class="text-[10px] uppercase tracking-widest border border-wl-border px-2 py-1 mr-1">${esc(u.blocked ? t('unblock') : t('block'))}</button>
            <button onclick="window.wl.adminDeleteUser('${esc(u.id)}')" class="text-[10px] uppercase tracking-widest border border-wl-border px-2 py-1">${esc(t('delete'))}</button>` : ''}
        </td>
    </tr>`).join('');
    const invites = (data.pending_invites || []).map(inv => `<tr class="border-b border-wl-border">
        <td class="py-2 text-xs">${esc(inv.email)}</td>
        <td class="py-2 text-xs text-wl-gray">${esc(fmtDate(inv.expires_at))}</td>
        <td class="py-2 text-right"><button onclick="window.wl.adminRevokeInvite('${esc(inv.id)}')" class="text-[10px] uppercase tracking-widest border border-wl-border px-2 py-1">${esc(t('revoke'))}</button></td>
    </tr>`).join('');
    setPage(`
        <h1 class="text-2xl font-serif mb-6">${esc(t('admin'))}</h1>
        <section class="mb-10 max-w-2xl">
            <h2 class="text-xs uppercase tracking-widest text-wl-gray mb-3">${esc(t('auth_settings'))}</h2>
            <form id="admin-form" class="space-y-3">
                <label class="block text-xs uppercase tracking-widest text-wl-gray">${esc(t('tmdb_key'))}
                    <input id="adm-tmdb" placeholder="${esc(data.tmdb_key_hint || '')}" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm">
                </label>
                <label class="block text-xs uppercase tracking-widest text-wl-gray">${esc(t('smtp_url'))}
                    <input id="adm-smtp" placeholder="${esc(data.smtp_display || '')}" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm">
                </label>
                <label class="block text-xs uppercase tracking-widest text-wl-gray">${esc(t('watchlog_url'))}
                    <input id="adm-url" value="${esc(data.watchlog_url || '')}" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm">
                </label>
                <div class="flex flex-wrap gap-4 text-xs">
                    <label><input id="adm-reg" type="checkbox" ${data.registration_enabled ? 'checked' : ''}> ${esc(t('registration'))}</label>
                    <label><input id="adm-pass" type="checkbox" ${data.password_enabled ? 'checked' : ''}> ${esc(t('password_login'))}</label>
                    <label><input id="adm-magic" type="checkbox" ${data.magic_link_enabled ? 'checked' : ''}> ${esc(t('magic_link'))}</label>
                </div>
                <label class="block text-xs uppercase tracking-widest text-wl-gray">${esc(t('default_login'))}
                    <select id="adm-default" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm">
                        <option value="magic" ${data.default_login === 'magic' ? 'selected' : ''}>magic</option>
                        <option value="password" ${data.default_login === 'password' ? 'selected' : ''}>password</option>
                    </select>
                </label>
                <details class="border-t border-wl-border pt-3" ${data.auth_oidc_enabled ? 'open' : ''}>
                    <summary class="text-xs uppercase tracking-widest text-wl-gray cursor-pointer">${esc(t('oidc_section'))}</summary>
                    <div class="mt-3 space-y-3">
                        <label class="flex items-center gap-2 text-xs"><input id="adm-oidc" type="checkbox" ${data.auth_oidc_enabled ? 'checked' : ''}> ${esc(t('oidc_enabled'))}</label>
                        <label class="block text-xs uppercase tracking-widest text-wl-gray">${esc(t('oidc_display_name'))}
                            <input id="adm-oidc-name" value="${esc(data.oidc_display_name || '')}" placeholder="PocketID" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm">
                        </label>
                        <label class="block text-xs uppercase tracking-widest text-wl-gray">${esc(t('oidc_issuer'))}
                            <input id="adm-oidc-issuer" value="${esc(data.oidc_issuer || '')}" placeholder="https://id.example.com" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm">
                            <span class="mt-1 block text-[10px] normal-case tracking-normal text-wl-gray">${esc(t('oidc_issuer_help'))}</span>
                        </label>
                        <label class="block text-xs uppercase tracking-widest text-wl-gray">${esc(t('oidc_client_id'))}
                            <input id="adm-oidc-client" value="${esc(data.oidc_client_id || '')}" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm">
                        </label>
                        <label class="block text-xs uppercase tracking-widest text-wl-gray">${esc(t('oidc_client_secret'))}
                            <input id="adm-oidc-secret" type="password" autocomplete="off" placeholder="${esc(data.oidc_client_secret_hint || t('oidc_secret_placeholder'))}" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm">
                        </label>
                        <label class="block text-xs uppercase tracking-widest text-wl-gray">${esc(t('oidc_groups_claim'))}
                            <input id="adm-oidc-groups-claim" value="${esc(data.oidc_groups_claim || 'groups')}" placeholder="groups" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm">
                            <span class="mt-1 block text-[10px] normal-case tracking-normal text-wl-gray">${esc(t('oidc_groups_claim_help'))}</span>
                        </label>
                        <label class="block text-xs uppercase tracking-widest text-wl-gray">${esc(t('oidc_admin_groups'))}
                            <input id="adm-oidc-admin-groups" value="${esc(data.oidc_admin_groups || '')}" placeholder="watchlog-admins" class="mt-1 w-full border border-wl-border px-3 py-2 text-sm">
                            <span class="mt-1 block text-[10px] normal-case tracking-normal text-wl-gray">${esc(t('oidc_admin_groups_help'))}</span>
                        </label>
                        <p class="text-[10px] text-wl-gray break-all">${esc(t('oidc_redirect_uri'))}: <code>${esc(window.location.origin + '/api/oauth2-redirect')}</code></p>
                        <p class="text-[10px] text-wl-gray">${esc(t('oidc_help'))}</p>
                    </div>
                </details>
                <button class="px-4 py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">${esc(t('save'))}</button>
            </form>
        </section>
        <section class="mb-10">
            <h2 class="text-xs uppercase tracking-widest text-wl-gray mb-3">${esc(t('users'))}</h2>
            <table class="w-full"><tbody>${users}</tbody></table>
        </section>
        <section class="max-w-2xl">
            <h2 class="text-xs uppercase tracking-widest text-wl-gray mb-3">${esc(t('invites'))}</h2>
            <table class="w-full mb-4"><tbody>${invites}</tbody></table>
            <form id="invite-form" class="flex gap-2">
                <input id="invite-email" type="email" placeholder="${esc(t('invite_email'))}" class="flex-1 border border-wl-border px-3 py-1.5 text-xs">
                <button class="px-3 py-1.5 text-xs uppercase tracking-widest border border-wl-border hover:border-black">${esc(t('invite'))}</button>
            </form>
            <div id="invite-result" class="mt-3"></div>
        </section>
    `);
    document.getElementById('admin-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        try {
            await api('/api/admin', { method: 'POST', body: {
                tmdb_key: document.getElementById('adm-tmdb').value.trim(),
                smtp_url: document.getElementById('adm-smtp').value.trim(),
                watchlog_url: document.getElementById('adm-url').value.trim(),
                registration_enabled: document.getElementById('adm-reg').checked,
                password_enabled: document.getElementById('adm-pass').checked,
                magic_link_enabled: document.getElementById('adm-magic').checked,
                default_login: document.getElementById('adm-default').value,
                oidc_enabled: document.getElementById('adm-oidc').checked,
                oidc_display_name: document.getElementById('adm-oidc-name').value.trim(),
                oidc_issuer: document.getElementById('adm-oidc-issuer').value.trim(),
                oidc_client_id: document.getElementById('adm-oidc-client').value.trim(),
                oidc_client_secret: document.getElementById('adm-oidc-secret').value,
                oidc_groups_claim: document.getElementById('adm-oidc-groups-claim').value.trim(),
                oidc_admin_groups: document.getElementById('adm-oidc-admin-groups').value.trim(),
            }});
            try { state.status = await api('/api/status'); } catch { /* ignore */ }
            toast(t('saved'));
            renderAdmin();
        } catch (err) { toast(err.message); }
    });
    document.getElementById('invite-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        try {
            const res = await api('/api/admin/invites', { method: 'POST', body: { email: document.getElementById('invite-email').value.trim() } });
            document.getElementById('invite-result').innerHTML = `<div class="border border-wl-border p-3"><div class="text-[10px] uppercase tracking-widest text-wl-gray mb-1">${esc(t('invite_link'))}</div><code class="text-xs break-all select-all">${esc(res.invite_link)}</code></div>`;
            document.getElementById('invite-email').value = '';
        } catch (err) { toast(err.message); }
    });
}

// ---------------- Imports ----------------

async function renderImportTVTime() {
    setPage(`<h1 class="text-2xl font-serif mb-2">${esc(t('import_tvtime'))}</h1>
        <p class="text-xs text-wl-gray mb-6">TVTime export ZIP</p>
        <form id="tvtime-form" class="space-y-4 max-w-lg">
            <input id="tvtime-file" type="file" accept=".zip" required class="block text-xs">
            <button class="px-4 py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">${esc(t('import_tvtime'))}</button>
        </form>
        <div id="tvtime-result" class="mt-6"></div>
        <div class="mt-8 flex gap-3 text-xs uppercase tracking-widest">
            <a href="#/import/history" class="px-3 py-2 border border-wl-border hover:border-black">${esc(t('import_history'))}</a>
            <button onclick="window.wl.refreshAllTMDB(this)" class="px-3 py-2 border border-wl-border hover:border-black">${esc(t('refresh_metadata'))}</button>
        </div>`);
    document.getElementById('tvtime-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        const file = document.getElementById('tvtime-file').files[0];
        if (!file) return;
        const out = document.getElementById('tvtime-result');
        out.innerHTML = loadingHtml();
        const fd = new FormData();
        fd.append('zipfile', file);
        try {
            const res = await api('/api/import', { method: 'POST', body: fd });
            out.innerHTML = `<div class="border border-wl-border p-4"><div class="text-xs uppercase tracking-widest mb-2">${esc(res.status === 'ok' ? t('saved') : (res.error || t('error')))}</div><pre class="text-[10px] text-wl-gray whitespace-pre-wrap max-h-64 overflow-auto">${esc((res.logs || []).join('\n'))}</pre></div>`;
        } catch (err) {
            out.innerHTML = errorHtml(err);
        }
    });
}

async function renderImportHistory() {
    const data = await api('/api/import/history');
    const batches = (data.batches || []).map(b => `<tr class="border-b border-wl-border">
        <td class="py-2 text-xs"><a href="#/import/history/${esc(b.id)}" class="underline">#${esc(b.id)}</a></td>
        <td class="py-2 text-xs">${esc(b.filename || b.source)}</td>
        <td class="py-2 text-xs text-wl-gray">${esc(b.status)}</td>
        <td class="py-2 text-xs text-wl-gray">${b.entries} / ${b.total_changes} / ${b.selected_changes}</td>
        <td class="py-2 text-xs text-wl-gray">${esc(fmtDate(b.created_at))}</td>
    </tr>`).join('');
    setPage(`<h1 class="text-2xl font-serif mb-2">${esc(t('import_history'))}</h1>
        <p class="text-xs text-wl-gray mb-6">Netflix ViewingHistory.csv</p>
        <form id="hist-form" class="space-y-3 max-w-lg mb-8">
            <input id="hist-file" type="file" accept=".csv,text/csv" required class="block text-xs">
            <button class="px-4 py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">${esc(t('import'))}</button>
        </form>
        <div id="hist-result" class="mb-6"></div>
        <table class="w-full mb-6"><tbody>${batches}</tbody></table>
        <a href="#/import" class="text-xs uppercase tracking-widest text-wl-gray">← ${esc(t('import_tvtime'))}</a>`);
    document.getElementById('hist-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        const file = document.getElementById('hist-file').files[0];
        if (!file) return;
        const fd = new FormData();
        fd.append('csvfile', file);
        try {
            const res = await api('/api/import/history', { method: 'POST', body: fd });
            go(`#/import/history/${res.batch_id}`);
        } catch (err) {
            document.getElementById('hist-result').innerHTML = errorHtml(err);
        }
    });
}

async function renderHistoryBatch(id) {
    const data = await api(`/api/import/history/${id}`);
    const batch = data.batch;
    const changes = data.changes || [];
    const unmatched = data.unmatched || [];
    const changesHtml = changes.map(c => `<tr class="border-b border-wl-border">
        <td class="py-2"><input type="checkbox" ${c.selected ? 'checked' : ''} onchange="window.wl.updateImportChange('${esc(batch.id)}', '${esc(c.id)}', {selected: this.checked})"></td>
        <td class="py-2 text-xs">${esc(c.type)}</td>
        <td class="py-2 text-xs">${esc(c.title)}${c.type === 'episode' ? ` S${String(c.season).padStart(2, '0')}E${String(c.episode).padStart(2, '0')}` : ''}</td>
        <td class="py-2 text-xs text-wl-gray">${esc(c.current_date || '—')}</td>
        <td class="py-2"><input type="date" value="${esc(c.new_date)}" onchange="window.wl.updateImportChange('${esc(batch.id)}', '${esc(c.id)}', {new_date: this.value})" class="border border-wl-border px-1 py-0.5 text-xs"></td>
        <td class="py-2 text-[10px] text-wl-gray">${c.applied ? '✓' : ''}</td>
    </tr>`).join('');
    const unmatchedHtml = unmatched.map(g => `<div class="border border-wl-border p-3 mb-2">
        <div class="flex justify-between gap-3 items-center">
            <div><div class="text-sm">${esc(g.name)} <span class="text-[10px] uppercase text-wl-gray">${esc(g.kind)} · ${g.count} · ${esc(g.seasons_label || '')}</span></div>
            <div class="text-[10px] text-wl-gray">${esc(g.sample || '')} (${esc(g.first_date)} - ${esc(g.last_date)})</div></div>
            ${data.tmdb_enabled ? `<button onclick="window.wl.searchImportTMDB('${esc(batch.id)}', '${esc(g.name)}', '${esc(g.kind)}')" class="px-3 py-1.5 text-[10px] uppercase tracking-widest border border-wl-border hover:border-black">${esc(t('search'))}</button>` : ''}
        </div>
        <div id="cand-${esc(g.name).replace(/[^a-zA-Z0-9]/g, '')}" class="mt-2 space-y-1"></div>
    </div>`).join('');
    setPage(`<h1 class="text-2xl font-serif mb-2">${esc(t('import_history'))} #${esc(batch.id)}</h1>
        <p class="text-xs text-wl-gray mb-6">${esc(batch.filename || '')} · ${esc(batch.status)} · ${batch.total_changes} cambios (${batch.selected_changes} sel.)</p>
        <div class="flex gap-3 mb-6">
            <button onclick="window.wl.applyImportBatch('${esc(batch.id)}')" class="px-4 py-2 text-xs uppercase tracking-widest border border-black hover:bg-black hover:text-white">${esc(t('save'))}</button>
            <button onclick="window.wl.deleteImportBatch('${esc(batch.id)}')" class="px-4 py-2 text-xs uppercase tracking-widest border border-wl-border hover:border-black">${esc(t('delete'))}</button>
            <a href="#/import/history" class="px-4 py-2 text-xs uppercase tracking-widest border border-wl-border">←</a>
        </div>
        <div id="batch-msg"></div>
        <section class="mb-8"><h2 class="text-xs uppercase tracking-widest text-wl-gray mb-3">Cambios</h2>
            <div class="overflow-x-auto"><table class="w-full"><tbody>${changesHtml}</tbody></table></div>
        </section>
        ${unmatched.length ? `<section><h2 class="text-xs uppercase tracking-widest text-wl-gray mb-3">Sin encontrar</h2>${unmatchedHtml}</section>` : ''}`);
}

async function renderSettingsPagePlaceholder() {}

// ---------------- Actions (exposed for inline handlers) ----------------

window.wl = {
    async logout() {
        stopRealtime();
        pb.authStore.clear();
        state.me = null;
        try { state.status = await api('/api/status'); } catch { /* keep cached status */ }
        go('#/');
        renderAuth();
    },
    async loadMoreCW(page) {
        if (cwLoading || !cwHasMore) return;
        cwLoading = true;
        const sentinel = document.getElementById('cw-sentinel');
        if (sentinel) sentinel.textContent = t('loading');
        let ok = false;
        try {
            const data = await api(`/api/continue-watching/json?page=${page}`);
            const list = document.getElementById('cw-list');
            const items = (data.items || []).filter(item => !cwSeen.has(String(item.show_id)));
            items.forEach(item => cwSeen.add(String(item.show_id)));
            if (list && items.length) list.insertAdjacentHTML('beforeend', items.map(cwItemHtml).join(''));
            state.dashPage = page;
            cwHasMore = !!data.has_more;
            ok = true;
            if (sentinel) sentinel.textContent = '';
            if (!cwHasMore) {
                if (cwObserver) {
                    cwObserver.disconnect();
                    cwObserver = null;
                }
                if (sentinel) sentinel.remove();
            }
        } catch (err) {
            toast(err.message);
            if (sentinel) sentinel.textContent = '';
        } finally {
            cwLoading = false;
            if (ok && cwHasMore) setupCWObserver();
        }
    },
    async markEpisode(showId, season, episode, btn) {
        if (btn) btn.disabled = true;
        try {
            await pb.collection('episodes').create({
                user_id: String(state.me.id), show_id: String(showId), external_id: 0,
                season_number: season, episode_number: episode, watched: true,
                watched_at: nowLocal(), runtime: 0,
            });
            const card = document.getElementById('cw-' + showId);
            if (card) { card.style.opacity = '0.3'; setTimeout(() => card.remove(), 300); }
            toast(t('saved'));
        } catch (err) { toast(pbError(err)); if (btn) btn.disabled = false; }
    },
    async snooze(showId) {
        try {
            const uid = String(state.me.id);
            const list = await pb.collection('user_shows').getFullList({ filter: `user_id = "${uid}" && show_id = "${showId}"` });
            if (list[0]) {
                await pb.collection('user_shows').update(list[0].id, { snoozed_until: '9999-12-31 00:00:00' });
                const card = document.getElementById('cw-' + showId);
                if (card) { card.style.opacity = '0.3'; setTimeout(() => card.remove(), 300); }
                toast(t('saved'));
            }
        } catch (err) { toast(pbError(err)); }
    },
    async toggleEpisode(showId, season, episode, watched, recId) {
        try {
            if (watched) {
                await pb.collection('episodes').delete(recId);
            } else {
                await pb.collection('episodes').create({
                    user_id: String(state.me.id), show_id: String(showId), external_id: 0,
                    season_number: season, episode_number: episode, watched: true,
                    watched_at: nowLocal(), runtime: 0,
                });
            }
            renderRoute();
        } catch (err) { toast(pbError(err)); }
    },
    async markSeason(showId, season, count, mark) {
        try {
            const uid = String(state.me.id);
            const eps = await pb.collection('episodes').getFullList({ filter: `user_id = "${uid}" && show_id = "${showId}" && season_number = ${season}` });
            const existing = new Map(eps.map(e => [e.episode_number, e]));
            if (mark) {
                for (let ep = 1; ep <= count; ep++) {
                    if (!existing.has(ep)) {
                        await pb.collection('episodes').create({
                            user_id: uid, show_id: String(showId), external_id: 0,
                            season_number: season, episode_number: ep, watched: true,
                            watched_at: nowLocal(), runtime: 0,
                        });
                    }
                }
            } else {
                for (const e of eps) await pb.collection('episodes').delete(e.id);
            }
            renderRoute();
        } catch (err) { toast(pbError(err)); }
    },
    async toggleShowFlag(usId, field, current) {
        try {
            await pb.collection('user_shows').update(usId, { [field]: !current });
            renderRoute();
        } catch (err) { toast(pbError(err)); }
    },
    async followShow(showId) {
        try {
            await pb.collection('user_shows').create({
                user_id: String(state.me.id), show_id: String(showId),
                is_followed: true, is_favorited: false, is_archived: false,
                episodes_seen: 0, followed_at: nowLocal(), updated_at: nowLocal(), snoozed_until: '',
            });
            toast(t('saved'));
            renderRoute();
        } catch (err) { toast(pbError(err)); }
    },
    async fetchShowTMDB(showId) {
        try { await api(`/api/shows/${showId}/fetch-tmdb`, { method: 'POST' }); toast(t('saved')); renderRoute(); }
        catch (err) { toast(err.message); }
    },
    async fillAired(showId) {
        try { const res = await api(`/api/shows/${showId}/fill-aired`, { method: 'POST' }); toast(`✓ ${res.filled || 0}`); renderRoute(); }
        catch (err) { toast(err.message); }
    },
    async toggleMovieWatched(umId, watched) {
        try {
            await pb.collection('user_movies').update(umId, { watched_at: watched ? '' : nowLocal() });
            renderRoute();
        } catch (err) { toast(pbError(err)); }
    },
    async setMovieDate(umId) {
        try {
            const val = document.getElementById('movie-date').value;
            if (!val) return;
            await pb.collection('user_movies').update(umId, { watched_at: localFromInput(val) });
            toast(t('saved'));
            renderRoute();
        } catch (err) { toast(pbError(err)); }
    },
    async addMovieWatched(movieId, watched) {
        try {
            await pb.collection('user_movies').create({
                user_id: String(state.me.id), movie_id: String(movieId),
                watched_at: watched ? nowLocal() : '',
            });
            renderRoute();
        } catch (err) { toast(pbError(err)); }
    },
    async addShow(tmdbId, btn) {
        if (btn) btn.disabled = true;
        try {
            const res = await api('/api/tmdb/add-show', { method: 'POST', body: { tmdb_id: tmdbId } });
            toast(t('saved'));
            if (res && res.id) go(`#/shows/${res.id}`); else renderRoute();
        } catch (err) { toast(err.message); if (btn) btn.disabled = false; }
    },
    async addMovie(tmdbId, btn) {
        if (btn) btn.disabled = true;
        try {
            await api('/api/tmdb/add-movie', { method: 'POST', body: { tmdb_id: tmdbId } });
            toast(t('saved'));
            renderRoute();
        } catch (err) { toast(err.message); if (btn) btn.disabled = false; }
    },
    async deleteKey(id) {
        try { await api(`/api/keys/${id}`, { method: 'DELETE' }); renderRoute(); }
        catch (err) { toast(err.message); }
    },
    async adminBlock(id) {
        try { await api(`/api/admin/users/${id}/block`, { method: 'POST' }); renderAdmin(); }
        catch (err) { toast(err.message); }
    },
    async adminDeleteUser(id) {
        if (!confirm('Delete user and all their data?')) return;
        try { await api(`/api/admin/users/${id}`, { method: 'DELETE' }); renderAdmin(); }
        catch (err) { toast(err.message); }
    },
    async adminRevokeInvite(id) {
        try { await api(`/api/admin/invites/${id}`, { method: 'DELETE' }); renderAdmin(); }
        catch (err) { toast(err.message); }
    },
    async refreshAllTMDB(btn) {
        if (btn) btn.disabled = true;
        try { const res = await api('/api/tmdb/fetch-all', { method: 'POST' }); toast(`✓ ${res.shows_fetched || 0}/${res.movies_fetched || 0}`); }
        catch (err) { toast(err.message); }
        finally { if (btn) btn.disabled = false; }
    },
    async updateImportChange(batchId, changeId, payload) {
        try { await api(`/api/import/history/${batchId}/change/${changeId}`, { method: 'POST', body: payload }); toast(t('saved')); }
        catch (err) { toast(err.message); }
    },
    async applyImportBatch(batchId) {
        try {
            const res = await api(`/api/import/history/${batchId}/apply`, { method: 'POST' });
            toast(`✓ ${res.applied || 0}`);
            renderHistoryBatch(batchId);
        } catch (err) { toast(err.message); }
    },
    async deleteImportBatch(batchId) {
        if (!confirm('Delete batch?')) return;
        try { await api(`/api/import/history/${batchId}`, { method: 'DELETE' }); go('#/import/history'); }
        catch (err) { toast(err.message); }
    },
    async searchImportTMDB(batchId, name, kind) {
        const el = document.getElementById('cand-' + name.replace(/[^a-zA-Z0-9]/g, ''));
        if (el) el.innerHTML = loadingHtml();
        try {
            const res = await api(`/api/import/history/${batchId}/tmdb?name=${encodeURIComponent(name)}&kind=${encodeURIComponent(kind)}`);
            if (el) el.innerHTML = (res.candidates || []).map(c => `<div class="flex justify-between gap-2 items-center border border-wl-border p-2">
                <div class="text-xs">${esc(c.title)} <span class="text-wl-gray">${esc(c.year || '')}</span></div>
                <button onclick="window.wl.resolveImportTMDB('${esc(batchId)}', '${esc(name).replace(/'/g, "\\'")}', '${esc(kind)}', ${c.tmdb_id})" class="px-2 py-1 text-[10px] uppercase tracking-widest border border-wl-border">${esc(t('add'))}</button>
            </div>`).join('') || `<p class="text-xs text-wl-gray">${esc(t('no_activity'))}</p>`;
        } catch (err) { if (el) el.innerHTML = errorHtml(err); }
    },
    async resolveImportTMDB(batchId, name, kind, tmdbId) {
        try {
            const res = await api(`/api/import/history/${batchId}/resolve`, { method: 'POST', body: { name, kind, tmdb_id: tmdbId } });
            toast(`✓ ${res.applied || 0}`);
            renderHistoryBatch(batchId);
        } catch (err) { toast(err.message); }
    },
};

// ---------------- Boot ----------------

async function boot() {
    applyTheme(localStorage.getItem('wl_theme') || 'system');
    try {
        state.status = await api('/api/status');
    } catch {
        state.status = { setup_complete: false };
    }
    if (state.status.setup_complete && pb.authStore.isValid) {
        try {
            state.me = await api('/api/me');
            state.lang = state.me.lang || state.lang;
            applyTheme(state.me.theme);
            startRealtime();
        } catch {
            pb.authStore.clear();
            state.me = null;
        }
    }
    state.route = parseHash();
    renderRoute();
}

window.addEventListener('hashchange', () => {
    state.route = parseHash();
    renderRoute();
});

boot();
