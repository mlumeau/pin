(() => {
    function qs(selector, root = document) {
        return root.querySelector(selector);
    }

    function qsa(selector, root = document) {
        return Array.from(root.querySelectorAll(selector));
    }

    function getValue(input) {
        return input ? (input.value || "").trim() : "";
    }

    function setText(el, value) {
        if (!el) {
            return;
        }
        el.textContent = value || "";
    }

    function initialsFrom(value) {
        const trimmed = (value || "").trim();
        if (!trimmed) {
            return "?";
        }
        return trimmed.slice(0, 1).toUpperCase();
    }

    function clearSection(sectionEl) {
        if (!sectionEl) {
            return;
        }
        const heading = sectionEl.querySelector("h2");
        Array.from(sectionEl.children).forEach((child) => {
            if (child !== heading) {
                child.remove();
            }
        });
    }

    function createQRButton(value, label) {
        const button = document.createElement("button");
        button.type = "button";
        button.className = "icon-button qr-toggle";
        button.dataset.qrValue = value;
        button.dataset.qrLabel = label;
        button.setAttribute("aria-label", `Show QR code for ${label}`);

        const icon = document.createElement("span");
        icon.className = "icon icon-qr";
        icon.setAttribute("aria-hidden", "true");
        button.appendChild(icon);

        return button;
    }

    function createCopyButton(targetID, ariaLabel) {
        const button = document.createElement("button");
        button.type = "button";
        button.className = "icon-button copy-button";
        button.dataset.copyTarget = targetID;
        button.dataset.copyFeedback = "Copied";
        button.setAttribute("aria-label", ariaLabel);

        const icon = document.createElement("span");
        icon.className = "icon icon-copy";
        icon.setAttribute("aria-hidden", "true");
        button.appendChild(icon);

        return button;
    }

    function refreshPreviewInteractions() {
        if (typeof window.initSettingsCopy === "function") {
            window.initSettingsCopy();
        }
        if (typeof window.initProfileQR === "function") {
            window.initProfileQR();
        }
    }

    const FIELD_IDS = {
        handle: "#handle",
        display_name: "#display_name",
        bio: "#bio",
        organization: "#organization",
        job_title: "#job_title",
        location: "#location",
        pronouns: "#pronouns",
        website: "#website",
        email: "#email_contact",
        phone: "#phone",
        address: "#address",
        birthdate: "#birthdate",
        languages: "#languages",
        timezone: "#timezone",
        atproto_handle: "#atproto_handle",
        atproto_did: "#atproto_did",
    };

    const VISIBILITY_INPUT_NAMES = {
        display_name: "visibility_display_name",
        bio: "visibility_bio",
        organization: "visibility_organization",
        job_title: "visibility_job_title",
        birthdate: "visibility_birthdate",
        location: "visibility_location",
        languages: "visibility_languages",
        timezone: "visibility_timezone",
        pronouns: "visibility_pronouns",
        email: "visibility_email",
        phone: "visibility_phone",
        address: "visibility_address",
        website: "visibility_website",
        atproto_handle: "visibility_atproto_handle",
        atproto_did: "visibility_atproto_did",
    };

    const SECTION_FIELDS = {
        basics: ["organization", "job_title", "birthdate", "location", "languages", "timezone"],
        contact: ["email", "phone", "address", "website"],
        atproto: ["atproto_handle", "atproto_did"],
    };

    const KEY_SPECS = [
        { id: "#key_pgp", visibility: "visibility_key_pgp", label: "pgp" },
        { id: "#key_ssh", visibility: "visibility_key_ssh", label: "ssh" },
        { id: "#key_age", visibility: "visibility_key_age", label: "age" },
        { id: "#key_activitypub", visibility: "visibility_key_activitypub", label: "activitypub" },
    ];

    function buildLinkItem(label, url, trailingEl) {
        if (!label || !url) {
            return null;
        }

        const li = document.createElement("li");
        li.className = "profile-link-item";

        const row = document.createElement("div");
        row.className = "profile-link-row";

        const link = document.createElement("a");
        link.href = url;
        link.rel = "me";
        link.target = "_blank";

        const left = document.createElement("span");
        left.textContent = label;

        const right = trailingEl || document.createElement("span");
        if (!trailingEl) {
            right.textContent = ">";
        }

        link.appendChild(left);
        link.appendChild(right);

        row.appendChild(link);
        row.appendChild(createQRButton(url, label));

        li.appendChild(row);
        return li;
    }

    window.initProfilePreview = function initProfilePreview() {
        const preview = qs("[data-profile-preview]");
        if (!preview) {
            return;
        }

        const toggle = qs("[data-preview-toggle]", preview);
        const modeLabels = qsa("[data-preview-label]", preview);
        const headerShortcut = qs("[data-profile-shortcut]");
        const form = qs("#profile-settings-form");
        const isLiveForm = !!form;

        if (preview.dataset.previewInitialized === "true") {
            if (typeof preview.__schedulePreviewRender === "function") {
                preview.__schedulePreviewRender();
            }
            return;
        }
        preview.dataset.previewInitialized = "true";

        let mode = preview.dataset.previewMode === "private" ? "private" : "public";
        let scheduleRender = () => {};

        function applyModeUI() {
            preview.dataset.previewMode = mode;
            modeLabels.forEach((label) => {
                label.classList.toggle("is-active", label.dataset.previewLabel === mode);
            });
            if (toggle) {
                toggle.checked = mode === "private";
            }
        }

        function updateProfileShortcut() {
            if (!headerShortcut) {
                return;
            }
            const profileURL = mode === "private" ? preview.dataset.profileUrlPrivate : preview.dataset.profileUrlPublic;
            if (!profileURL) {
                return;
            }
            headerShortcut.textContent = mode === "private" ? "View private profile →" : "View public profile →";
            headerShortcut.setAttribute("href", profileURL);
            headerShortcut.removeAttribute("hidden");
        }

        function setMode(nextMode) {
            mode = nextMode === "private" ? "private" : "public";
            scheduleRender();
        }

        if (!isLiveForm) {
            const publicPane = qs('[data-preview-pane="public"]', preview);
            const privatePane = qs('[data-preview-pane="private"]', preview);

            function renderSnapshotMode() {
                applyModeUI();
                if (publicPane) {
                    publicPane.classList.toggle("is-hidden", mode !== "public");
                }
                if (privatePane) {
                    privatePane.classList.toggle("is-hidden", mode !== "private");
                }
                updateProfileShortcut();
                refreshPreviewInteractions();
            }

            scheduleRender = renderSnapshotMode;

            if (toggle) {
                toggle.addEventListener("change", () => {
                    setMode(toggle.checked ? "private" : "public");
                });
            }

            preview.__schedulePreviewRender = scheduleRender;
            renderSnapshotMode();
            return;
        }

        const root = qs('[data-preview-pane="public"]', preview) || preview;
        const state = {
            scheduled: false,
        };

        const formInputs = Object.fromEntries(
            Object.entries(FIELD_IDS).map(([field, selector]) => [field, qs(selector, form)]),
        );

        const visibilityInputs = Object.fromEntries(
            Object.entries(VISIBILITY_INPUT_NAMES).map(([field, name]) => [field, qs(`input[name="${name}"]`, form)]),
        );

        const sectionEls = {
            basics: qs('[data-preview-section="basics"]', root),
            contact: qs('[data-preview-section="contact"]', root),
            custom: qs('[data-preview-section="custom"]', root),
            links: qs('[data-preview-section="links"]', root),
            social: qs('[data-preview-section="social"]', root),
            atproto: qs('[data-preview-section="atproto"]', root),
            domains: qs('[data-preview-section="domains"]', root),
            wallets: qs('[data-preview-section="wallets"]', root),
            keys: qs('[data-preview-section="keys"]', root),
        };

        const nameEl = qs("[data-preview-display-name]", root);
        const bioEl = qs("[data-preview-bio]", root);
        const pronounsEl = qs("[data-preview-pronouns]", root);
        const fallbackEl = qs("[data-preview-fallback]", root);
        const avatarEl = qs("[data-preview-avatar]", root);

        function isVisible(field, value) {
            if (!value) {
                return false;
            }
            if (mode === "private") {
                return true;
            }
            const visibilityInput = visibilityInputs[field];
            if (!visibilityInput) {
                return true;
            }
            return visibilityInput.value !== "private";
        }

        function setField(field, value) {
            const visible = isVisible(field, value);

            const valueEl = qs(`[data-preview-value="${field}"]`, root);
            if (valueEl) {
                setText(valueEl, value);
            }

            const itemEl = qs(`[data-preview-item="${field}"]`, root);
            if (itemEl) {
                itemEl.classList.toggle("is-hidden", !visible);
            }
        }

        function updateSectionVisibility(name) {
            const sectionEl = sectionEls[name];
            if (!sectionEl) {
                return;
            }
            const hasVisibleItems = qsa("[data-preview-item]", sectionEl).some((item) => !item.classList.contains("is-hidden"));
            sectionEl.classList.toggle("is-hidden", !hasVisibleItems);
        }

        function updateExportLinks(handle) {
            const exportBase = handle ? `/${handle}` : "";
            qsa("[data-preview-export]", root).forEach((link) => {
                const suffix = link.dataset.previewExport || "";
                link.setAttribute("href", `${exportBase}${suffix}`);
            });
        }

        function rowIsPrivate(row, name) {
            const visibility = getValue(qs(`input[name="${name}"]`, row)) || "public";
            return mode === "public" && visibility === "private";
        }

        function collectCustomFields() {
            const list = qs("#custom-fields-list", form);
            if (!list) {
                return null;
            }

            const out = {};
            qsa(".list-row", list).forEach((row) => {
                const key = getValue(qs('input[name="custom_key"]', row));
                const value = getValue(qs('input[name="custom_value"]', row));
                if (!key || !value || rowIsPrivate(row, "custom_visibility")) {
                    return;
                }
                out[key] = value;
            });

            return out;
        }

        function collectLinks() {
            const list = qs("#links-list", form);
            if (!list) {
                return null;
            }

            const out = [];
            qsa(".list-row", list).forEach((row) => {
                const label = getValue(qs('input[name="link_label"]', row));
                const url = getValue(qs('input[name="link_url"]', row));
                if (!label || !url || rowIsPrivate(row, "link_visibility")) {
                    return;
                }
                out.push({ Label: label, URL: url });
            });

            return out;
        }

        function collectSocial() {
            const list = qs("#social-list", form);
            if (!list) {
                return null;
            }

            const out = [];
            qsa(".list-row", list).forEach((row) => {
                const label = getValue(qs('input[name="social_label"]', row));
                const url = getValue(qs('input[name="social_url"]', row));
                if (!label || !url || rowIsPrivate(row, "social_visibility")) {
                    return;
                }
                out.push({
                    Label: label,
                    URL: url,
                    Verified: row.getAttribute("title") === "Verified profiles cannot be edited here.",
                });
            });

            return out;
        }

        function collectDomains() {
            const list = qs("#domain-verify-list", form);
            if (!list) {
                return null;
            }

            const out = [];
            qsa(".domain-verify-row", list).forEach((row) => {
                if (row.getAttribute("data-domain-verified") !== "true") {
                    return;
                }
                if (rowIsPrivate(row, "verified_domain_visibility")) {
                    return;
                }

                const domain = row.getAttribute("data-domain") || getValue(qs('input[name="verified_domain"]', row));
                if (domain) {
                    out.push({ Domain: domain });
                }
            });

            return out;
        }

        function collectWallets() {
            const list = qs("#wallets-list", form);
            if (!list) {
                return null;
            }

            const out = [];
            qsa(".wallet-row", list).forEach((row) => {
                const address = getValue(qs('input[name="wallet_address"]', row));
                const label = getValue(qs(".wallet-label-input", row)) || getValue(qs(".wallet-label-select", row));
                if (!label || !address || rowIsPrivate(row, "wallet_visibility")) {
                    return;
                }
                out.push({ Label: label, Address: address });
            });

            return out;
        }

        function collectKeys() {
            const out = [];
            let foundAny = false;

            KEY_SPECS.forEach((spec) => {
                const input = qs(spec.id, form);
                if (!input) {
                    return;
                }
                foundAny = true;

                const value = getValue(input);
                const visibility = getValue(qs(`input[name="${spec.visibility}"]`, form)) || "public";
                if (!value || (mode === "public" && visibility === "private")) {
                    return;
                }
                out.push({ Algorithm: spec.label, Key: value });
            });

            return foundAny ? out : null;
        }

        function renderCustomFields(fields) {
            const sectionEl = sectionEls.custom;
            clearSection(sectionEl);
            if (!sectionEl || !fields || Object.keys(fields).length === 0) {
                if (sectionEl) {
                    sectionEl.classList.add("is-hidden");
                }
                return;
            }

            Object.entries(fields).forEach(([key, value]) => {
                const p = document.createElement("p");
                p.className = "meta";

                const strong = document.createElement("strong");
                strong.textContent = key;

                p.appendChild(strong);
                p.appendChild(document.createElement("br"));
                p.appendChild(document.createTextNode(value));
                sectionEl.appendChild(p);
            });

            sectionEl.classList.remove("is-hidden");
        }

        function renderLinks(links) {
            const sectionEl = sectionEls.links;
            clearSection(sectionEl);
            if (!sectionEl || !links || links.length === 0) {
                if (sectionEl) {
                    sectionEl.classList.add("is-hidden");
                }
                return;
            }

            const list = document.createElement("ul");
            list.className = "links";
            links.forEach((entry) => {
                const item = buildLinkItem(entry.Label || entry.label || "", entry.URL || entry.url || "");
                if (item) {
                    list.appendChild(item);
                }
            });

            sectionEl.classList.toggle("is-hidden", !list.children.length);
            if (list.children.length) {
                sectionEl.appendChild(list);
            }
        }

        function renderSocial(socialProfiles) {
            const sectionEl = sectionEls.social;
            clearSection(sectionEl);
            if (!sectionEl || !socialProfiles || socialProfiles.length === 0) {
                if (sectionEl) {
                    sectionEl.classList.add("is-hidden");
                }
                return;
            }

            const list = document.createElement("ul");
            list.className = "links";
            socialProfiles.forEach((entry) => {
                const verified = entry.Verified === true || entry.verified === true;
                let trailing = null;
                if (verified) {
                    trailing = document.createElement("span");
                    trailing.className = "badge";
                    trailing.textContent = "verified";
                }
                const item = buildLinkItem(entry.Label || entry.label || "", entry.URL || entry.url || "", trailing);
                if (item) {
                    list.appendChild(item);
                }
            });

            sectionEl.classList.toggle("is-hidden", !list.children.length);
            if (list.children.length) {
                sectionEl.appendChild(list);
            }
        }

        function renderDomains(domains) {
            const sectionEl = sectionEls.domains;
            clearSection(sectionEl);
            if (!sectionEl || !domains || domains.length === 0) {
                if (sectionEl) {
                    sectionEl.classList.add("is-hidden");
                }
                return;
            }

            const list = document.createElement("ul");
            list.className = "links";
            domains.forEach((entry) => {
                const domain = entry.Domain || entry.domain || "";
                if (!domain) {
                    return;
                }

                const li = document.createElement("li");
                const link = document.createElement("a");
                link.href = `https://${domain}`;
                link.rel = "me";
                link.target = "_blank";

                const left = document.createElement("span");
                left.textContent = domain;

                const right = document.createElement("span");
                right.textContent = ">";

                link.appendChild(left);
                link.appendChild(right);
                li.appendChild(link);
                list.appendChild(li);
            });

            sectionEl.classList.toggle("is-hidden", !list.children.length);
            if (list.children.length) {
                sectionEl.appendChild(list);
            }
        }

        function renderWallets(wallets) {
            const sectionEl = sectionEls.wallets;
            clearSection(sectionEl);
            if (!sectionEl || !wallets || wallets.length === 0) {
                if (sectionEl) {
                    sectionEl.classList.add("is-hidden");
                }
                return;
            }

            const grid = document.createElement("div");
            grid.className = "wallet-pill-grid";

            wallets.forEach((wallet, index) => {
                const label = wallet.Label || wallet.label || "";
                const address = wallet.Address || wallet.address || "";
                if (!label || !address) {
                    return;
                }

                const card = document.createElement("div");
                card.className = "wallet-pill-card";

                const labelEl = document.createElement("span");
                labelEl.className = "wallet-pill-label";
                labelEl.textContent = label.toUpperCase();

                const pill = document.createElement("span");
                pill.className = "copy-pill copy-pill-actions marquee wallet-pill-value";

                const id = `preview-wallet-value-${mode}-${index}`;
                const valueEl = document.createElement("span");
                valueEl.className = "copy-pill-text";
                valueEl.id = id;
                valueEl.textContent = address;

                pill.appendChild(valueEl);
                pill.appendChild(createCopyButton(id, "Copy wallet address"));
                pill.appendChild(createQRButton(address, `${label.toUpperCase()} wallet`));

                card.appendChild(labelEl);
                card.appendChild(pill);
                grid.appendChild(card);
            });

            sectionEl.classList.toggle("is-hidden", !grid.children.length);
            if (grid.children.length) {
                sectionEl.appendChild(grid);
            }
        }

        function renderKeys(keys) {
            const sectionEl = sectionEls.keys;
            clearSection(sectionEl);
            if (!sectionEl || !keys || keys.length === 0) {
                if (sectionEl) {
                    sectionEl.classList.add("is-hidden");
                }
                return;
            }

            const list = document.createElement("div");
            list.className = "key-pill-list";

            keys.forEach((entry, index) => {
                const algo = entry.Algorithm || entry.algorithm || "";
                const key = entry.Key || entry.key || "";
                if (!algo || !key) {
                    return;
                }

                const card = document.createElement("div");
                card.className = "key-pill-card";

                const labelEl = document.createElement("span");
                labelEl.className = "key-pill-label";
                labelEl.textContent = algo;

                const pill = document.createElement("span");
                pill.className = "copy-pill copy-pill-actions marquee key-pill-value";

                const id = `preview-key-value-${mode}-${index}`;
                const valueEl = document.createElement("span");
                valueEl.className = "copy-pill-text";
                valueEl.id = id;
                valueEl.textContent = key;

                pill.appendChild(valueEl);
                pill.appendChild(createCopyButton(id, "Copy public key"));

                card.appendChild(labelEl);
                card.appendChild(pill);
                list.appendChild(card);
            });

            sectionEl.classList.toggle("is-hidden", !list.children.length);
            if (list.children.length) {
                sectionEl.appendChild(list);
            }
        }

        function renderTop() {
            const handle = getValue(formInputs.handle);
            const displayName = getValue(formInputs.display_name);
            const visibleDisplayName = isVisible("display_name", displayName) ? displayName : "";
            const bio = getValue(formInputs.bio);
            const pronouns = getValue(formInputs.pronouns);

            setText(nameEl, visibleDisplayName || handle || "Profile");

            if (bioEl) {
                setText(bioEl, bio);
                bioEl.classList.toggle("is-hidden", !isVisible("bio", bio));
            }

            if (pronounsEl) {
                setText(pronounsEl, pronouns);
                pronounsEl.classList.toggle("is-hidden", !isVisible("pronouns", pronouns));
            }

            Object.entries({
                organization: formInputs.organization,
                job_title: formInputs.job_title,
                birthdate: formInputs.birthdate,
                location: formInputs.location,
                languages: formInputs.languages,
                timezone: formInputs.timezone,
                email: formInputs.email,
                phone: formInputs.phone,
                address: formInputs.address,
                website: formInputs.website,
                atproto_handle: formInputs.atproto_handle,
                atproto_did: formInputs.atproto_did,
            }).forEach(([field, input]) => {
                setField(field, getValue(input));
            });

            Object.keys(SECTION_FIELDS).forEach(updateSectionVisibility);

            if (fallbackEl) {
                fallbackEl.textContent = initialsFrom(visibleDisplayName || handle);
            }

            if (avatarEl && handle) {
                avatarEl.src = `/${handle}/profile-picture?s=128`;
            }

            updateExportLinks(handle);
        }

        function renderCollections() {
            renderCustomFields(collectCustomFields());
            renderLinks(collectLinks());
            renderSocial(collectSocial());
            renderDomains(collectDomains());
            renderWallets(collectWallets());
            renderKeys(collectKeys());
        }

        function renderNow() {
            state.scheduled = false;
            applyModeUI();
            renderTop();
            renderCollections();
            updateProfileShortcut();
            refreshPreviewInteractions();
        }

        scheduleRender = function scheduleRender() {
            if (state.scheduled) {
                return;
            }
            state.scheduled = true;
            if (typeof window.requestAnimationFrame === "function") {
                window.requestAnimationFrame(renderNow);
                return;
            }
            window.setTimeout(renderNow, 0);
        };

        if (toggle) {
            toggle.addEventListener("change", () => {
                setMode(toggle.checked ? "private" : "public");
            });
        }

        form.addEventListener("input", scheduleRender);
        form.addEventListener("change", scheduleRender);
        form.addEventListener("click", (event) => {
            if (event.target.closest(".remove-row, .domain-delete")) {
                window.setTimeout(scheduleRender, 0);
            }
        });

        preview.__schedulePreviewRender = scheduleRender;
        renderNow();
    };
})();
