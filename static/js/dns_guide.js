// Keep the preview independent of site submission and discard late replies.
function dnsGuide() {
    const host = window.location.hostname;
    const initialIP = /^\d+(\.\d+){3}$/.test(host) ? host : '';
    let revision = 0, timer, request;
    return {
        messages: {
            protocol: t('dns.protocol'),
            path: t('dns.path'),
            port: t('dns.port'),
            invalid: t('dns.invalid'),
            failed: t('dns.failed'),
            missing: t('dns.missing'),
            observed: t('dns.observed'),
            matched: t('dns.matched'),
            mixed: t('dns.mixed'),
            different: t('dns.different'),
        },
        expanded: false, checking: false, pending: false, problem: '', checkedAt: '',
        address: '', target: '', manual: false,
        get privateIP() {
            return /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(this.target);
        },
        records: [], groups: [], suggestion: '', duplicate: false,
        destroy() {
            ++revision;
            this.cancel();
        },
        cancel() {
            clearTimeout(timer);
            request?.abort();
        },
        preview(main, aliases, editingIP = false) {
            const version = ++revision;
            this.cancel();
            this.checking = this.pending = false;
            this.checkedAt = this.suggestion = this.problem = '';
            if (!editingIP) {
                this.records = [];
                this.groups = [];
            }
            this.duplicate = false;
            main = main.trim().toLowerCase();
            if (!main) return;
            const list = aliases.toLowerCase().split('\n').map(s => s.trim()).filter(Boolean);
            const names = new Set([main, ...list]);
            this.duplicate = names.size < list.length + 1;
            let issue;
            for (const name of names) {
                if (name.includes('://')) issue = 'protocol';
                else if (/[/?#]/.test(name)) issue = 'path';
                else if (name.includes(':')) issue = 'port';
                else if (name.length > 253 || !/^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$/.test(name)) issue = 'invalid';
                if (issue) {
                    this.problem = issue;
                    return;
                }
            }
            names.delete(main);
            this.pending = true;
            timer = setTimeout(() => this.load(main, [...names], false, version), 250);
        },
        check() {
            const [main, ...aliases] = this.records.map(r => r.domain);
            if (main && !this.checking) this.load(main, aliases, true, ++revision);
        },
        async load(domain, aliases, check, version) {
            request = new AbortController();
            this.checking = check;
            this.checkedAt = '';
            try {
                const {data} = await api('/websites/dns-guide', {
                    method: 'POST', silent: true, timeout: 13000, signal: request.signal,
                    body: {domain, aliases, check, target: this.manual ? this.address.trim() : initialIP}
                });
                if (version !== revision) return;
                this.problem = '';
                this.target = data.target;
                if (!this.manual) this.address = data.target;
                this.suggestion = data.suggestion;
                this.records = data.records;
                const zones = new Map();
                for (const record of data.records) {
                    if (!zones.has(record.zone)) zones.set(record.zone, []);
                    zones.get(record.zone).push(record);
                }
                this.groups = Array.from(zones, ([zone, rows]) => ({zone, rows}));
                if (check) this.checkedAt = new Date().toLocaleTimeString();
            } catch {
                if (version === revision) this.problem = 'failed';
            } finally {
                if (version === revision) this.checking = this.pending = false;
            }
        },
        async copy(value) {
            try {
                if (navigator.clipboard) await navigator.clipboard.writeText(value);
                else {
                    const input = document.createElement('textarea');
                    input.value = value;
                    this.$root.appendChild(input);
                    input.select();
                    try {
                        if (!document.execCommand('copy')) throw new Error();
                    } finally { input.remove(); }
                }
                showToast(t('dns.copied'), 'success');
            } catch { showToast(t('dns.copy_failed'), 'error'); }
        }
    };
}
