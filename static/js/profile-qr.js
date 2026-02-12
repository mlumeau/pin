(() => {
    const modal = document.getElementById("profile-item-qr-modal");
    const qrCard = document.getElementById("profile-item-qr-card");
    const qrImage = modal ? modal.querySelector(".profile-qr-image") : null;
    const qrMeta = document.getElementById("profile-item-qr-meta");
    let initialized = false;
    let activeTrigger = null;

    function closeModal() {
        if (!modal) {
            return;
        }
        modal.setAttribute("aria-hidden", "true");
        modal.classList.remove("is-open");
        document.body.classList.remove("profile-qr-open");
        if (activeTrigger) {
            activeTrigger.focus();
            activeTrigger = null;
        }
    }

    function openModal(button) {
        if (!modal || !qrCard || !qrImage) {
            return;
        }

        const qrValue = (button.dataset.qrValue || "").trim();
        if (!qrValue) {
            return;
        }

        const qrLabel = (button.dataset.qrLabel || "").trim();
        qrCard.setAttribute("data-qr", qrValue);
        qrImage.alt = qrLabel ? `QR code for ${qrLabel}` : "QR code";
        if (qrMeta) {
            qrMeta.textContent = qrLabel;
        }
        if (window.PinQR && typeof window.PinQR.renderInContainer === "function") {
            window.PinQR.renderInContainer(qrCard);
        }

        modal.setAttribute("aria-hidden", "false");
        modal.classList.add("is-open");
        document.body.classList.add("profile-qr-open");
        activeTrigger = button;
    }

    function onDocumentClick(event) {
        const openButton = event.target.closest(".qr-toggle[data-qr-value]");
        if (openButton) {
            event.preventDefault();
            openModal(openButton);
            return;
        }

        if (!modal) {
            return;
        }

        const closeButton = event.target.closest("#profile-item-qr-modal [data-qr-close='true']");
        if (closeButton) {
            event.preventDefault();
            closeModal();
        }
    }

    function onDocumentKeydown(event) {
        if (event.key === "Escape" && modal && modal.classList.contains("is-open")) {
            closeModal();
        }
    }

    function initProfileQR() {
        if (!modal || initialized) {
            return;
        }
        initialized = true;
        document.addEventListener("click", onDocumentClick);
        document.addEventListener("keydown", onDocumentKeydown);
    }

    window.initProfileQR = initProfileQR;

    if (!modal) {
        return;
    }

    if (document.readyState === "loading") {
        document.addEventListener("DOMContentLoaded", initProfileQR);
    } else {
        initProfileQR();
    }
})();
