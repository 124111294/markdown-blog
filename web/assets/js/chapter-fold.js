(function () {
    // 常量定义
    var TOGGLE_CLASSNAME = 'expanded',
        CHAPTER = '.chapter',
        ARTICLES = '.articles',
        TRIGGER_TEMPLATE = '<i class="exc-trigger fa"></i>',
        LS_NAMESPACE = 'expChapters';

    /**
     * 初始化侧边栏折叠功能
     */
    var init = function () {
        // 为所有有子菜单的章节添加触发器图标
        var chapterLink = $(ARTICLES).parent(CHAPTER).children('a');
        
        chapterLink.each(function() {
            if ($(this).find('.exc-trigger').length === 0) {
                $(this).append($(TRIGGER_TEMPLATE));
            }
        });
        
        // 绑定点击事件 - 使用事件委托确保动态内容也能正常工作
        $('nav').off('click.chapterFold').on('click.chapterFold', CHAPTER + ' > a', function (e) {
            var $link = $(this);
            var $chapter = $link.closest(CHAPTER);
            
            // 只有当该章节有子菜单时才处理折叠（即文件夹）
            if ($chapter.find(ARTICLES).length > 0) {
                e.preventDefault();
                e.stopPropagation();
                
                // 只切换当前文件夹的状态，不影响其他文件夹
                if ($chapter.hasClass(TOGGLE_CLASSNAME)) {
                    collapse($chapter);
                } else {
                    expand($chapter);
                }
            }     
        });

        // 第一步：确保所有文件夹初始化为折叠状态
        collapseAllChapters();
        
        // 第二步：恢复用户之前保存的展开状态（可选，如果希望记住用户操作）
        // restoreExpandedState();
        
        // 第三步：展开当前激活文章所在的父级路径（确保当前文章可见）
        var activeChapter = $(CHAPTER + '.active');
        if (activeChapter.length > 0) {
            // 只展开当前文章的直接父级路径，不展开其他无关文件夹
            expandActivePath(activeChapter);
        }
    };
    
    /**
     * 折叠所有章节（初始化时使用）
     */
    var collapseAllChapters = function() {
        $(CHAPTER).each(function() {
            var $chapter = $(this);
            // 移除 expanded 类，但不保存到 localStorage（避免覆盖用户的真实偏好）
            if ($chapter.hasClass(TOGGLE_CLASSNAME)) {
                $chapter.removeClass(TOGGLE_CLASSNAME);
                var $articles = $chapter.children(ARTICLES);
                if ($articles.length > 0) {
                    $articles.hide(); // 立即隐藏，不使用动画以提升初始化速度
                }
            }
        });
    };
    
    /**
     * 展开激活文章所在的父级路径
     * @param {jQuery} $activeChapter - 当前激活的章节元素
     */
    var expandActivePath = function($activeChapter) {
        // 展开当前激活的章节（如果是文件夹）
        if ($activeChapter.find(ARTICLES).length > 0) {
            expand($activeChapter);
        }
        
        // 递归展开所有父级文件夹
        $activeChapter.parents(CHAPTER).each(function() {
            var $parentChapter = $(this);
            // 只展开父级文件夹，不改变其子文件夹的状态
            if (!$parentChapter.hasClass(TOGGLE_CLASSNAME)) {
                expand($parentChapter);
            }
        });
    };
    
    /**
     * 从 localStorage 恢复展开状态
     */
    var restoreExpandedState = function () {
        try {
            var map = JSON.parse(localStorage.getItem(LS_NAMESPACE)) || {};
            $(CHAPTER).each(function () {
                var $chapter = $(this);
                var link = $chapter.children('a').attr('href');
                if (link && map[link]) {
                    expand($chapter);
                }
            });
        } catch (e) {
            console.warn('Failed to restore expanded state:', e);
        }
    };

    /**
     * 折叠章节
     * @param {jQuery} $chapter - 要折叠的章节元素
     */
    var collapse = function ($chapter) {
        if ($chapter.length && $chapter.hasClass(TOGGLE_CLASSNAME)) {
            $chapter.removeClass(TOGGLE_CLASSNAME);
            saveExpandedState($chapter, false);

            // 添加折叠动画效果
            var $articles = $chapter.children(ARTICLES);
            $articles.stop(true, true).slideUp(200);
        }
    };

    /**
     * 展开章节
     * @param {jQuery} $chapter - 要展开的章节元素
     */
    var expand = function ($chapter) {
        if ($chapter.length && !$chapter.hasClass(TOGGLE_CLASSNAME)) {
            $chapter.addClass(TOGGLE_CLASSNAME);
            saveExpandedState($chapter, true);

            // 添加展开动画效果
            var $articles = $chapter.children(ARTICLES);
            $articles.stop(true, true).slideDown(200);
        }
    };

    /**
     * 保存展开状态到 localStorage
     * @param {jQuery} $chapter - 章节元素
     * @param {boolean} isExpanded - 是否展开
     */
    // 每个文件夹独立保存状态
    var saveExpandedState = function ($chapter, isExpanded) {
        var link = $chapter.children('a').attr('href'); // 使用 href 作为唯一标识
        if (!link || link === 'javascript:void(0)') return;

        var map = JSON.parse(localStorage.getItem(LS_NAMESPACE)) || {};
        map[link] = isExpanded; // 独立存储每个文件夹的状态
        localStorage.setItem(LS_NAMESPACE, JSON.stringify(map));
    };

    // DOM 加载完成后初始化
    $(document).ready(function () {
        init();
    });
})();
