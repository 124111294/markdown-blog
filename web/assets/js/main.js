(function () {
    // 代码高亮初始化
    hljs.highlightAll();
    hljs.addPlugin(new CopyButtonPlugin());

    var KEY_THEME_STATE = 'blog_theme_state';
    var $book = $('.book');
    var $themeAction = $('.js-theme-action');
    var $themeCss = document.getElementById('theme-css');

    // 初始化主题
    changeTheme(true);

    // 主题切换按钮点击事件
    $themeAction.on('click', function (event) {
        event.stopPropagation();
        changeTheme(false);
    });

    /**
     * 切换主题（深色/浅色）
     * @param {boolean} isInit - 是否为初始化
     */
    function changeTheme(isInit = false) {
        var color = isInit ? getThemeState().color : (getThemeState().color == 'dark' ? 'white' : 'dark');
        setThemeState(color);
        saveThemeState(color);
    }

    /**
     * 获取当前主题状态
     * @returns {Object} 主题状态对象
     */
    function getThemeState() {
        var themeState = JSON.parse(sessionStorage.getItem(KEY_THEME_STATE)) || {};
        themeState.color !== undefined || (themeState.color = 'dark');
        return themeState;
    }

    /**
     * 保存主题状态到 sessionStorage
     * @param {string} color - 主题颜色
     */
    function saveThemeState(color) {
        sessionStorage.setItem(KEY_THEME_STATE, JSON.stringify({
            color: color,
        }));
    }

    /**
     * 应用主题状态
     * @param {string} color - 主题颜色
     */
    function setThemeState(color) {
        if (color == 'dark') {
            $book.addClass('color-theme-2');
            $themeAction.html('<i class="fa fa-sun-o"></i>');
            $themeCss.href = "/static/css/github-markdown-css/dark.css";
        } else {
            $book.removeClass('color-theme-2');
            $themeAction.html('<i class="fa fa-moon-o"></i>');
            $themeCss.href = "/static/css/github-markdown-css/white.css";
        }
    }

    /**
     * 展开所有父级文件夹
     * @param {jQuery} $activeLink - 激活的链接元素
     */
    window.expandParentFolders = function ($activeLink) {
        if (!$activeLink) return;

        var $parentArticles = $activeLink.closest('ul.articles');

        $parentArticles.each(function () {
            var $parentChapter = $(this).closest('li.chapter');
            if ($parentChapter.length && !$parentChapter.hasClass('expanded')) {
                $parentChapter.addClass('expanded');
            }
        });
    };

    /**
     * 更新导航激活状态
     * @param {jQuery} $activeLink - 激活的链接元素
     */
    window.updateActiveNav = function ($activeLink) {
        // 移除所有激活状态
        $('.summary li.chapter').removeClass('active');

        // 为当前项及其所有父级添加激活状态
        $activeLink.closest('li.chapter').addClass('active');

        var $parentLi = $activeLink.closest('ul.articles').closest('li.chapter');
        while ($parentLi.length > 0) {
            $parentLi.addClass('active');
            $parentLi = $parentLi.parent('ul.articles').closest('li.chapter');
        }
    };

    /**
     * 更新页面标题
     * @param {string} title - 新标题
     */
    window.updatePageTitle = function (title) {
        var siteTitle = $('meta[name="site-title"]').attr('content') || document.title.split(' - ')[1];
        document.title = title + ' - ' + siteTitle;
    };

    /**
     * 更新浏览器URL（不刷新页面）
     * @param {string} path - 新路径
     */
    window.updateUrl = function (path) {
        if (window.history && window.history.pushState) {
            window.history.pushState({ path: path }, '', path);
        }
    };

    /**
     * 滚动到激活的导航项
     */
    window.scrollToActiveNav = function () {
        var $activeItem = $('.summary li.chapter.active');
        if ($activeItem.length > 0) {
            var $bookSummary = $('.book-summary');
            var activeOffset = $activeItem.offset().top;
            var summaryOffset = $bookSummary.offset().top;
            var scrollTop = activeOffset - summaryOffset - ($bookSummary.height() / 2);
            
            $bookSummary.animate({
                scrollTop: scrollTop
            }, 300);
        }
    };

    // 监听浏览器后退/前进按钮
    window.addEventListener('popstate', function (e) {
        if (e.state && e.state.path) {
            loadArticle(e.state.path, null);
        }
    });

    // Toast 通知工具函数
    window.showToast = function (message, type = 'info', duration = 3000) {
        const toast = document.createElement('div');
        toast.className = `toast-notification ${type}`;

        let icon = '';
        switch (type) {
            case 'success':
                icon = '<i class="fa fa-check-circle toast-icon"></i>';
                break;
            case 'error':
                icon = '<i class="fa fa-times-circle toast-icon"></i>';
                break;
            case 'warning':
                icon = '<i class="fa fa-exclamation-triangle toast-icon"></i>';
                break;
            default:
                icon = '<i class="fa fa-info-circle toast-icon"></i>';
        }

        toast.innerHTML = `
            ${icon}
            <span class="toast-message">${message}</span>
            <span class="toast-close"><i class="fa fa-times"></i></span>
        `;

        document.body.appendChild(toast);

        const closeBtn = toast.querySelector('.toast-close');
        closeBtn.addEventListener('click', () => {
            removeToast(toast);
        });

        setTimeout(() => {
            removeToast(toast);
        }, duration);
    };

    /**
     * 移除 Toast 通知
     * @param {HTMLElement} toast - Toast 元素
     */
    function removeToast(toast) {
        toast.style.animation = 'fadeOut 0.3s ease-out forwards';
        setTimeout(() => {
            if (toast.parentNode) {
                toast.parentNode.removeChild(toast);
            }
        }, 300);
    }

    // 页面加载完成后，滚动到激活的导航项
    $(document).ready(function() {
        setTimeout(function() {
            scrollToActiveNav();
        }, 100);
    });
})();
