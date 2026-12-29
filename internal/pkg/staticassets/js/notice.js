// Closure notice dismissal. The choice is kept for the browser session and
// belongs to one closing period, so the next one shows again.
(function () {
    var notice = document.querySelector('.wh-notice[data-notice-key]');
    var button = notice && notice.querySelector('.wh-notice-close');
    if (!button) return;
    var storageKey = 'wh-notice-dismissed';
    var period = notice.getAttribute('data-notice-key');
    try {
        if (sessionStorage.getItem(storageKey) === period) {
            notice.hidden = true;
            return;
        }
    } catch (e) { /* storage blocked: the notice stays dismissible per page */ }
    button.hidden = false;
    button.addEventListener('click', function () {
        notice.hidden = true;
        try { sessionStorage.setItem(storageKey, period); } catch (e) { /* see above */ }
    });
})();
