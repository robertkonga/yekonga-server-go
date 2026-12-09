// @ts-nocheck

// Payload encryption for servers with config endToEndEncryption. A request
// body is sent as {encrypted: "<cipher>"} and the response comes back the
// same way. The server's endToEndEncryptionMode picks the scheme:
//  - "legacy": AES-CBC with the server's fixed key and IV (what CryptoJS
//    clients send with CryptoJS.AES.encrypt(text, key, {iv})).
//  - "session": this page makes a P-256 key pair, sends its public key with
//    each request ("key", or the X-Yekonga-Encryption-Key header when there
//    is no body) and both sides derive an AES-256-GCM key from it.
// It uses Web Crypto, which browsers only provide on HTTPS and localhost.
class YekongaEncryption {
    constructor(config) {
        this.config = config || null;
        this._keys = null;
    }

    // The settings the server sent with /yekonga/yekonga.js, or with /config.
    static serverConfig() {
        if (typeof window == 'undefined') return null;
        if (window.YekongaServer && window.YekongaServer.encryption) return window.YekongaServer.encryption;

        const config = window.systemConfig;
        if (config && config.endToEndEncryption) {
            return {
                enabled: true,
                mode: config.endToEndEncryptionMode || 'legacy',
                publicKey: config.encryptionPublicKey,
                routes: config.encryptionRoutes,
                key: config.cryptojsKey,
                iv: config.cryptojsIv,
            };
        }

        return null;
    }

    // One instance for the page, so every request uses the same keys. The
    // server's settings may arrive after this script, so it's made once they
    // are there.
    static shared() {
        if (!YekongaEncryption._shared || !YekongaEncryption._shared.config) {
            YekongaEncryption._shared = new YekongaEncryption(YekongaEncryption.serverConfig());
        }

        return YekongaEncryption._shared;
    }

    get enabled() {
        return !!(this.config && this.config.enabled);
    }

    // Whether the server encrypts this request. `config.routes` is the
    // server's list of its encrypted routes: regular expressions on the URL's
    // path, by method.
    covers(url, method) {
        if (!this.enabled || !this.config.routes) return false;

        const routes = this.config.routes[String(method || 'POST').toUpperCase()] || [];
        let path;

        try {
            const page = (typeof window != 'undefined' && window.location) ? window.location.href : undefined;
            path = new URL(url, page).pathname;
        } catch (error) {
            return false;
        }

        return routes.some((route) => new RegExp(route).test(path));
    }

    get isSession() {
        return this.enabled && this.config.mode == 'session';
    }

    get _subtle() {
        const crypto = (typeof globalThis != 'undefined') ? globalThis.crypto : null;
        if (!crypto || !crypto.subtle) {
            throw new Error('Yekonga encryption needs Web Crypto, which is only available on HTTPS or localhost');
        }

        return crypto.subtle;
    }

    static toBase64(bytes) {
        let text = '';
        for (let i = 0; i < bytes.length; i += 0x8000) {
            text += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
        }

        return btoa(text);
    }

    static fromBase64(text) {
        const decoded = atob(text);
        const bytes = new Uint8Array(decoded.length);
        for (let i = 0; i < decoded.length; i++) bytes[i] = decoded.charCodeAt(i);

        return bytes;
    }

    static fromHex(text) {
        const bytes = new Uint8Array(text.length / 2);
        for (let i = 0; i < bytes.length; i++) bytes[i] = parseInt(text.substr(i * 2, 2), 16);

        return bytes;
    }

    // The keys are made once and reused for every request of this page.
    _load() {
        if (!this._keys) {
            this._keys = this.isSession ? this._sessionKeys() : this._legacyKeys();
            this._keys.catch(() => { this._keys = null; });
        }

        return this._keys;
    }

    async _legacyKeys() {
        const key = await this._subtle.importKey('raw', YekongaEncryption.fromHex(this.config.key), { name: 'AES-CBC' }, false, ['encrypt', 'decrypt']);

        return { key: key, iv: YekongaEncryption.fromHex(this.config.iv) };
    }

    async _sessionKeys() {
        const subtle = this._subtle;
        const curve = { name: 'ECDH', namedCurve: 'P-256' };
        const pair = await subtle.generateKey(curve, false, ['deriveBits']);
        const publicKey = new Uint8Array(await subtle.exportKey('raw', pair.publicKey));
        const serverKey = YekongaEncryption.fromBase64(this.config.publicKey);

        const secret = await subtle.deriveBits({ name: 'ECDH', public: await subtle.importKey('raw', serverKey, curve, false, []) }, pair.privateKey, 256);
        const salt = new Uint8Array(publicKey.length + serverKey.length);
        salt.set(publicKey, 0);
        salt.set(serverKey, publicKey.length);

        const key = await subtle.deriveKey(
            { name: 'HKDF', hash: 'SHA-256', salt: salt, info: new TextEncoder().encode('yekonga-e2e-v1') },
            await subtle.importKey('raw', secret, 'HKDF', false, ['deriveKey']),
            { name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt']
        );

        return { key: key, publicKey: YekongaEncryption.toBase64(publicKey) };
    }

    // The envelope to send in place of `value`.
    async encrypt(value) {
        if (!this.enabled) return value;

        const keys = await this._load();
        const data = new TextEncoder().encode(JSON.stringify(value));

        if (!this.isSession) {
            const cipher = await this._subtle.encrypt({ name: 'AES-CBC', iv: keys.iv }, keys.key, data);

            return { encrypted: YekongaEncryption.toBase64(new Uint8Array(cipher)) };
        }

        const nonce = globalThis.crypto.getRandomValues(new Uint8Array(12));
        const cipher = new Uint8Array(await this._subtle.encrypt(
            { name: 'AES-GCM', iv: nonce, additionalData: new TextEncoder().encode('yekonga-e2e-v1|req') }, keys.key, data
        ));
        const message = new Uint8Array(nonce.length + cipher.length);
        message.set(nonce, 0);
        message.set(cipher, nonce.length);

        return { encrypted: YekongaEncryption.toBase64(message), key: keys.publicKey };
    }

    // The value of a response. A response that isn't an envelope (encryption
    // is off, or the server refused the request) is returned as it is.
    async decrypt(body) {
        if (!this.enabled || !body || typeof body.encrypted != 'string') return body;

        const keys = await this._load();
        const message = YekongaEncryption.fromBase64(body.encrypted);
        let data;

        if (!this.isSession) {
            data = await this._subtle.decrypt({ name: 'AES-CBC', iv: keys.iv }, keys.key, message);
        } else {
            data = await this._subtle.decrypt(
                { name: 'AES-GCM', iv: message.subarray(0, 12), additionalData: new TextEncoder().encode('yekonga-e2e-v1|res') },
                keys.key, message.subarray(12)
            );
        }

        return JSON.parse(new TextDecoder().decode(data));
    }

    // Headers for a request with no body (GET, DELETE), so the server can
    // still encrypt its response.
    async headers() {
        if (!this.isSession) return {};

        return { 'X-Yekonga-Encryption-Key': (await this._load()).publicKey };
    }
}

if (typeof window != 'undefined') {
    window.YekongaEncryption = YekongaEncryption;
}

class YekongaCloudFunction {
    constructor(options) {
        this.socket;
        this.socketSystem;
        this.customSockets = {}
        this._options;
        this._webRTC = null;
        this._listeners = {};
        this._socketId;

        this._options = (options) ? options : {};
        if (!this._options.host) {
            this._options.host = window.YekongaServer.host;
        }
        this._socketId = this.uuid;
        this._ownEncryption = this._options.encryption ? new YekongaEncryption(this._options.encryption) : null;
        this._initSocket();
    }

    // The `encryption` option, or the page's (the server's settings).
    get _encryption() {
        return this._ownEncryption || YekongaEncryption.shared();
    }

    webRTC({userId, roomId, profile}) {
        const url = `${this.url}/peer`; 
        if(!this._webRTC) {
            this._webRTC = new WebRTC({userId, profile, url});
        }

        if(roomId) {
            this._webRTC.room(roomId);
        }

        return this._webRTC;
    } 

    live(model, query, callback, name, id = null) {
        this.graphql(query, callback, name, true);
        this._listeners[name] = { id, model, query, callback, loading: false };
    }

    liveUpdate(query, name) {
        if (this._listeners[name]) {
            this._listeners[name].query = query;

            this.graphql(this._listeners[name].query, this._listeners[name].callback, name, true);
        }
    }

    liveRemove(id) {
        this._listeners[id] = undefined;
    }

    async fetch(query, callback = null) {
        return await this.graphql(query, callback);
    }

    async graphql(query, callback = null, name = null, isSocket = false, data = null) {
        if (name && this._listeners[name] && this._listeners[name].loading) return;
        if (name && this._listeners[name]) this._listeners[name].loading = true;
        
        const url = `${this.url}/${window.YekongaServer.graphql}`;
        const token = window.localStorage.getItem('token');

        let content = {};
        let headers = {
            'Accept': 'application/json',
            'Content-Type': 'application/json',
            'Upgrade-Insecure-Requests': 1
        }

        if (token && token.trim() != '') headers['Authorization'] = `Bearer ${token}`;

        let bodyFormData = {
            query: query,
            variables: ((data) ? { input: data } : null),
            operationName: null,
        }

        const encryption = this._encryption;

        try {
            // With endToEndEncryption the body goes as {encrypted: "<cipher>"}.
            bodyFormData = await encryption.encrypt(bodyFormData);
        } catch (error) {
            if (name && this._listeners[name]) this._listeners[name].loading = false;
            console.error(error);

            return { errors: { message: error.message } };
        }

        if (isSocket) {
            return this._graphqlSocket(name, bodyFormData, headers);
        } else {
            try {
                await window.axios.post(`${url}`, bodyFormData, {
                    method: 'POST',
                    headers: headers,
                }).then(async (response) => {
                    var body = await encryption.decrypt(response.data);
                    content = (body.data) ? body.data : body;
                    if (typeof callback == 'function') callback(content);
                }).catch(async (error) => {
                    if (error.response) {
                        content.errors = await encryption.decrypt(error.response.data).catch(() => error.response.data);
                    } else if (error.request) {
                        content.errors = { message: error.request.statusText };
                        if (!content.errors.message || (content.errors.message && content.errors.message.trim() == '')) {
                            content.errors.message = error.toString();
                            window.customAlert(content.errors.message, 'danger', 8000);
                        }
                    } else {
                        content.errors = { message: error.message };
                    }
                });
            } catch (error) {
                content.errors = error;
            }
        }

        if (name && this._listeners[name]) this._listeners[name].loading = false;
        if (content.errors) console.error(content.errors);

        return content;
    }

    setChannel(namespace, options = {}) {
        if (window.YekongaSocket) {
            if(!this.customSockets[namespace]) {
                this.customSockets[namespace] = window.YekongaSocket(`${this.socketUrl}/${namespace}`, options);
            }
        }

        return null;
    }

    setSocket(namespace, options = {}) {
        this.setChannel(namespace, options);

        return this.of(namespace);
    }

    of(namespace) {
        return this.customSockets[namespace];
    }

    _initSocket() {
        const $this = this;
        let socketChecker = setInterval(() => {
            if (window.YekongaSocket) {
                $this._setSocketListeners();

                clearInterval(socketChecker);
                socketChecker = undefined;
            }
        }, 500);
    }

    _setSocketListeners() {
        const $this = this;
        const proto = (window.YekongaServer.proto == 'https') ? 'wss' : 'ws';
        
        const token = window.localStorage.token || "MY_SECRET_TOKEN";
        const options = {
            extraHeaders: {},
            reconnection: true,
            reconnectionAttempts: 10,
            upgrade: true,  
            transports: [
                // "polling",
                "websocket",
            ],
            withCredentials: false
        }; 

        if (token && token.trim() != '') {
            options.extraHeaders.Authorization = `Bearer ${token}`;
            options.auth = { token };
            options.query = { token }
        }
        
        if (window.YekongaSocket) {
            this.socket = window.YekongaSocket(`${this.socketUrl}`, { ...options, namespace: '/'});
            this.socketSystem = window.YekongaSocket(`${this.socketUrl}`, { ...options, namespace: '/system' });
 
            this.socket.on('connect', () => {
                console.debug(`${$this._socketId} connect`);

                $this.socket.emit('subscribe', $this._socketId);
                $this._refreshListeners($this);
            })

            this.socket.on('message', (data) => {
                console.log('message from server', data)
            })

            this.socket.on('graphql-response', ({ listener, body }) => {
                if ($this._listeners[listener] && typeof $this._listeners[listener].callback == 'function') {
                    $this._encryption.decrypt(body).then((content) => {
                        $this._listeners[listener].callback(content);
                    }).catch((error) => {
                        console.error(error);
                    }).finally(() => {
                        if ($this._listeners[listener]) $this._listeners[listener].loading = false;
                    });
                }
            })

            this.socket.on('database', ({ action, model, id }) => {
                console.log(`Database ${action} on model ${model} with id ${id}`);

                $this._refreshListeners($this, model, action, id);
            });
        }

    }

    _refreshListeners($this, model = null, action = null, id = null) {
        for (const name in $this._listeners) {
            if (Object.hasOwnProperty.call($this._listeners, name)) {
                const elem = $this._listeners[name];
                if (elem) {
                    if (!model) {
                        $this.graphql(elem.query, elem.callback, name, true);
                    } else {
                        if (elem && !elem.loading && typeof elem.callback == 'function') {
                            if (elem.id && id) {
                                if ((Array.isArray(id) && id.includes(elem.id)) || elem.id == id) {
                                    $this.graphql(elem.query, elem.callback, name, true);
                                }
                            } else {
                                if (Array.isArray(elem.model) && elem.model.includes(model)) {
                                    $this.graphql(elem.query, elem.callback, name, true);
                                } else if (elem.model == model) {
                                    $this.graphql(elem.query, elem.callback, name, true);
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    _graphqlSocket(name, body, headers) {
        if (this.socket) {
            this.socket.emit('graphql-request', {
                room: this._socketId,
                listener: name,
                body: body,
                headers: headers
            });
        }
    }

    get url() {
        if(this._options.baseUrl) {
            return this._options.baseUrl;
        } else if(window.YekongaServer.baseUrl) {
            return window.YekongaServer.baseUrl;
        }

        const proto = window.YekongaServer.proto;
        const host = this._options.host;
        
        return `${proto}://${host}`;
    }
    
    get socketUrl() {
        const proto = (window.YekongaServer.proto == 'https') ? 'wss' : 'ws';
        const host = this._options.host;

        return `${proto}://${this.url.split('://').pop()}`;
    }

    get uuid() {
        var dt = new Date().getTime();
        return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, function(c) {
            var r = (dt + Math.random() * 16) % 16 | 0;
            dt = Math.floor(dt / 16);
            return (c == 'x' ? r : (r & 0x3 | 0x8)).toString(16);
        });
    }
}

if(typeof window.YekongaServer == 'undefined') {
    window.YekongaServer = {}
}

window.YekongaServer.app = function(name) {
    if (typeof name == 'undefined') {
        return window.YekongaServer.Applications['default'];
    }

    return window.YekongaServer.Applications[name];
}

window.YekongaServer.Config = function(name, options) {
    if (!options && typeof name == 'object') {
        window.YekongaServer.Applications['default'] = new YekongaCloudFunction(name);
    } else {
        window.YekongaServer.Applications[name] = new YekongaCloudFunction(options);

        if (!YekongaServer[name]) {
            Object.defineProperty(YekongaServer, name, {
                get: function() { return window.YekongaServer.Applications[name]; }
            });
        } else {
            console.error(`The app name is allready preserved`)
        }
    }

    return window.YekongaServer.Applications[name];
}



// Request helpers. With the server's endToEndEncryption on, a request to one
// of its encrypted routes (GraphQL, REST API) is sent as {encrypted: "<cipher>"}
// and its response is decrypted; every other request goes as it is.

// Each resolves to { status, data, errors }.
window.$ajaxGet = async (url) => {
    const urlToUse = url ? url : (window.$baseUrl + window.$prefixUrl);
    const res = await processRequestWithToken({
        url: urlToUse,
        method: "GET",
        headers: {
            'Content-Type': 'application/json',
        },
        retry: true,
    });

    return res;
}

// options: { headers }
window.$ajaxPost = async (url, body, options) => {
    const urlToUse = url ? url : (window.$baseUrl + window.$prefixUrl);
    const res = await processRequestWithToken({
        url: urlToUse,
        method: "POST",
        headers: {
            // 'Content-Type': 'application/json',
            ...(options ? options.headers : null)
        },
        body: JSON.stringify(body),
        retry: true,
    });

    return res;
}

window.$ajaxRequest = async ({ url, body, method, headers }) => {
    const urlToUse = url ? url : (window.$baseUrl + window.$prefixUrl);
    const res = await processRequestWithToken({
        url: urlToUse,
        method: method,
        headers: {
            'Content-Type': 'application/json',
            ...headers
        },
        body: JSON.stringify(body),
        retry: true,
    });

    return res;
}

// options: { headers, onUploadProgress({ loaded, total }) }
window.$ajaxUpload = async (url, body, options) => {
    let urlToUse = "";

    if (url && (url.startsWith('http://') || url.startsWith('https://'))) {
        urlToUse = url;
    } else {
        let prefix = ((window.$prefixUrl && window.$prefixUrl.startsWith('/dev'))
            ? window.$prefixUrl.substring(4)
            : window.$prefixUrl) || '';

        if (!prefix.endsWith('/')) prefix += '/';
        if (url && url.startsWith('/')) url = url.substring(1);

        url = url ? url : 'graphql';
        if (url.startsWith('/auth')) {
            prefix = '';
        } else if (url.startsWith('auth')) {
            prefix = '/';
        }

        urlToUse = prefix + (url ? url : 'upload');
    }

    // A JSON body for an encrypted route goes as an envelope. Files (FormData)
    // go to the upload routes, which are not encrypted.
    const isForm = (typeof FormData != 'undefined') && body instanceof FormData;
    const encryption = YekongaEncryption.shared();
    const encrypted = !isForm && encryption.covers(urlToUse, "POST");
    let payload = body;
    let encryptionHeaders = {};

    if (encrypted) {
        payload = await encryption.encrypt(body);
        encryptionHeaders = await encryption.headers();
    }

    return new Promise((resolve, reject) => {
        if (!url) {
            return reject(new Error("URL is required"));
        }

        const xhr = new XMLHttpRequest();

        // 1. Setup Progress Tracking
        if (options && options.onUploadProgress) {
            xhr.upload.onprogress = (event) => {
                if (event.lengthComputable) {
                    options.onUploadProgress({
                        loaded: event.loaded,
                        total: event.total
                    });
                }
            };
        }

        xhr.open("POST", urlToUse);

        // 2. Set Headers
        Object.entries({ ...(options ? options.headers : null), ...encryptionHeaders }).forEach(([key, value]) => {
            xhr.setRequestHeader(key, value);
        });

        // 3. Handle Response
        xhr.onload = async () => {
            let response = xhr.responseText;
            let responseText = xhr.responseText;

            try {
                response = JSON.parse(xhr.responseText);
            } catch (e) {}

            if (encrypted) {
                try {
                    response = await encryption.decrypt(response);
                    if (typeof response != 'string') responseText = JSON.stringify(response);
                } catch (e) {
                    return reject(e);
                }
            }

            if (xhr.status >= 200 && xhr.status < 300) {
                resolve(response);
            } else {
                reject({
                    status: xhr.status,
                    statusText: xhr.statusText,
                    body: responseText
                });
            }
        };

        xhr.onerror = () => reject(new Error("Network Error"));

        // 4. Send Body (Automatic handling for FormData or JSON)
        if (isForm) {
            xhr.send(payload);
        } else {
            xhr.setRequestHeader("Content-Type", "application/json");
            xhr.send(JSON.stringify(payload));
        }
    });
}

window.$ajaxGraphql = async (query, variables, url) => {
    let urlToUse = "";

    if (url && (url.startsWith('http://') || url.startsWith('https://'))) {
        urlToUse = url;
    } else {
        let prefix = "";

        if (!url || !url.startsWith('/')) {
            prefix = ((window.$prefixUrl && window.$prefixUrl.startsWith('/dev'))
                ? window.$prefixUrl.substring(4)
                : window.$prefixUrl) || '';

            if (!prefix.endsWith('/')) prefix += '/';
            if (url && url.startsWith('/')) url = url.substring(1);

            url = url ? url : 'graphql';
            if (url.startsWith('/auth')) {
                prefix = '';
            } else if (url.startsWith('auth')) {
                prefix = '/';
            }
        }

        urlToUse = prefix + url;
    }

    let res = await processRequestWithToken({
        url: urlToUse,
        body: JSON.stringify({
            query,
            variables: variables ? variables : {},
        }),
        method: "POST",
        retry: true
    });

    return res
}

// Resolves once no token refresh is running.
const yekongaRefreshDone = () => new Promise((resolve) => {
    if (!window.isRefreshing) return resolve(true);

    const timer = setInterval(() => {
        if (!window.isRefreshing) {
            clearInterval(timer);
            resolve(true);
        }
    }, 100);
});

// The envelope, as text, for a JSON body. A body that isn't JSON is sent as
// it is.
const yekongaEncryptBody = async (encryption, body) => {
    let value = body;

    if (typeof body == 'string') {
        try {
            value = JSON.parse(body);
        } catch (error) {
            return body;
        }
    } else if (!body || body.constructor !== Object && !Array.isArray(body)) {
        return body;
    }

    return JSON.stringify(await encryption.encrypt(value));
};

// body is the request's text. Resolves to { status, data, errors }.
const processRequestWithToken = async ({ url, body, headers, method = "POST", retry = true }) => {
    
    try {
        await yekongaRefreshDone();
        
        const encryption = YekongaEncryption.shared();
        const encrypted = encryption.covers(url, method);

        const requestInit = {
            method: method,
            headers: new Headers(headers ? headers : {
                'Content-Type': 'application/json',
                "Accept": "application/json",
            }),
            credentials: 'include',
        }

        if (encrypted) {
            // The key the server encrypts the response with (session mode).
            Object.entries(await encryption.headers()).forEach(([key, value]) => requestInit.headers.set(key, value));
        }

        if (body) requestInit.body = encrypted ? await yekongaEncryptBody(encryption, body) : body;

        const response = await fetch(url, requestInit);

        if (response.status == 401) {
            if (retry) {
                let status = await window.$refreshAccessToken(null, url);

                if (status) {
                    return await processRequestWithToken({ url, body, headers, method, retry: false })
                }
            }
        }

        // A response that isn't an envelope (another route, or the server
        // refused the request) comes back from decrypt as it is.
        const data = await encryption.decrypt(await response.json());

        // Check for GraphQL errors at the top level
        if (data.errors && data.errors.length > 0) {
            return {
                status: response.status,
                data: data.data || null,
                errors: data.errors,
            };
        }

        // console.log("processRequestWithToken", data)
        return {
            status: response.status,
            data: data.data || data, // handle cases where data is returned directly
            errors: [],
        };
    } catch (error) {
        // Network unreachable -> returns your 502
        return {
            status: 502,
            data: null,
            errors: [{ message: error.message || 'Network request failed' }],
        };
    }
};

window.$refreshAccessToken = async (moduleName, url) => {
    if (!window.isRefreshing) {
        window.isRefreshing = true;

        let authBase = (window.$authBase)? window.$authBase: `/auth`;

        const response = await fetch(url? url: `${authBase}/refresh`, {
                method: 'GET',
                credentials: 'include',  // Ensure cookies are sent with the request
                headers: {
                    "Accept": "application/json",
                    "Accept-Content": "application/json",
                },
            });

        if (![401,402,403].includes(response.status)) {
            try {
                const data = await response.json();

                if (
                    data
                    && (
                        (data.access_token && data.refresh_token)
                        || (data.accessToken && data.refreshToken)
                    )
                ) {
                    let access = data.access_token || data.accessToken;
                    let refresh = data.refresh_token || data.refreshToken;

                    localStorage.setItem('accessToken', JSON.stringify(access));
                    localStorage.setItem('refreshToken', JSON.stringify(refresh));
                }
            } catch (error) {
                console.error("window.$refreshAccessToken", error)
            }

            window.lastRefreshingStatus = true;
            window.isRefreshing = false;

            return window.lastRefreshingStatus;
        }

        window.lastRefreshingStatus = false;
        window.isRefreshing = false;

        return window.lastRefreshingStatus;
    }

    return await (new Promise((resolve, reject) => {
        var timer = setInterval(()=>{
            if(!window.isRefreshing) {
                clearInterval(timer);
                resolve(window.lastRefreshingStatus)
            }
        }, 50)
    }))
}