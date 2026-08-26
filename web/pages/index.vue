<script setup lang="ts">
const noticeVisible = ref(true)
const feedbackVisible = ref(false)

const menuItems = [
  { title: '买菜邀请', icon: 'produce', description: '拼多多买菜活动入口' },
  { title: '现金大转盘', icon: 'wheel', description: '现金大转盘活动入口' },
  { title: '现金大富翁', icon: 'dice', description: '现金大富翁活动入口' },
  { title: '天天领现金', icon: 'cash', description: '天天领现金活动入口' }
]

function showComingSoon() {
  feedbackVisible.value = true
  window.setTimeout(() => { feedbackVisible.value = false }, 1800)
}
</script>

<template>
  <main class="home-page">
    <header class="home-header">
      <NuxtLink to="/" class="wordmark" aria-label="eak.cn 首页">eak.cn</NuxtLink>
      <NuxtLink to="/user" class="profile-button" aria-label="我的数据">
        <span class="profile-head" />
        <span class="profile-body" />
      </NuxtLink>
    </header>

    <Transition name="notice">
      <section v-if="noticeVisible" class="notice-bar" aria-label="公告">
        <span class="notice-dot" aria-hidden="true">
          <svg viewBox="0 0 24 24" focusable="false">
            <path d="M4 10.5v3h3.2l6.1 4.1V6.4L7.2 10.5H4Z" fill="currentColor" />
            <path d="M15.3 8.7a5.1 5.1 0 0 1 0 6.6M17.5 6.6a8.1 8.1 0 0 1 0 10.8" fill="none" stroke="currentColor" stroke-linecap="round" stroke-width="1.8" />
            <path d="M7.1 13.7 8 18h2.4l-1.2-4.1" fill="currentColor" />
          </svg>
        </span>
        <p>公告：减减卡拉人头码将封禁，诚信组队...</p>
        <button type="button" class="icon-button close-button" aria-label="关闭公告" @click="noticeVisible = false">
          <span aria-hidden="true" />
          <span aria-hidden="true" />
        </button>
      </section>
    </Transition>

    <NuxtLink to="/lucky-bag" class="feature-card">
      <span class="feature-orb feature-orb-large" aria-hidden="true" />
      <span class="feature-orb feature-orb-small" aria-hidden="true">›</span>
      <img src="/images/lucky-bag-home.svg" alt="" class="feature-icon">
      <span class="feature-copy">
        <strong>福袋组队</strong>
        <span>快速匹配可用福袋码</span>
      </span>
    </NuxtLink>

    <section class="menu-list" aria-label="活动入口">
      <button
        v-for="item in menuItems"
        :key="item.title"
        type="button"
        class="menu-card"
        :aria-label="item.description"
        @click="showComingSoon"
      >
        <span class="menu-icon" aria-hidden="true">
          <svg v-if="item.icon === 'produce'" viewBox="0 0 80 80">
            <path d="M40 20c-8-7-17-6-24 2-7 8-6 20 3 27l21 16 21-16c9-7 10-19 3-27-7-8-16-9-24-2Z" fill="#ed1821" />
            <path d="M43 22c8 7 12 14 11 22-1 9-8 16-19 20l-13-10c8-6 13-13 15-21 1-4 2-8 6-11Z" fill="#ffcc12" />
            <path d="M37 19c-2-7 1-12 5-16M29 20c-6-3-9-7-9-12M45 17c5-4 9-7 15-6" fill="none" stroke="#53aa31" stroke-linecap="round" stroke-width="5" />
            <path d="M38 34h11M36 43h10M34 51h9" fill="none" stroke="#f36b13" stroke-linecap="round" stroke-width="3" />
          </svg>
          <svg v-else-if="item.icon === 'wheel'" viewBox="0 0 80 80">
            <circle cx="40" cy="40" r="31" fill="#fff" stroke="#f0f2f3" stroke-width="7" />
            <circle cx="40" cy="40" r="25" fill="#ff4a4b" />
            <circle cx="40" cy="40" r="19" fill="#ef1d26" />
            <text x="40" y="50" fill="#fff" font-size="28" font-weight="700" text-anchor="middle">领</text>
          </svg>
          <svg v-else-if="item.icon === 'dice'" viewBox="0 0 80 80">
            <path d="M22 23c1-5 5-8 10-9l25 8c5 2 7 6 6 12l-3 25c-1 6-5 9-10 9L25 60c-5-2-7-6-7-11l4-26Z" fill="#f52222" />
            <g fill="#fff">
              <ellipse cx="38" cy="27" rx="5" ry="3.5" transform="rotate(20 38 27)" />
              <ellipse cx="26" cy="38" rx="4" ry="6" transform="rotate(-24 26 38)" />
              <ellipse cx="53" cy="42" rx="4" ry="6" transform="rotate(22 53 42)" />
              <ellipse cx="34" cy="53" rx="4" ry="6" transform="rotate(-26 34 53)" />
              <ellipse cx="53" cy="58" rx="4" ry="3" transform="rotate(20 53 58)" />
            </g>
          </svg>
          <svg v-else viewBox="0 0 80 80">
            <path d="M21 19h38v43H21z" fill="#fa2929" />
            <path d="M21 19h38v8L40 35 21 27z" fill="#ff3838" />
            <circle cx="40" cy="37" r="7" fill="#ffe1d7" />
          </svg>
        </span>
        <span class="menu-title">{{ item.title }}</span>
        <span class="menu-arrow" aria-hidden="true">›</span>
      </button>
    </section>

    <footer class="home-footer">
      <NuxtLink to="/about" class="footer-link">关于</NuxtLink>
      <NuxtLink to="/notice-group" class="footer-link footer-link-wide">交流群</NuxtLink>
      <button type="button" class="footer-link" @click="showComingSoon">反馈</button>
    </footer>

    <Transition name="toast">
      <p v-if="feedbackVisible" class="toast" role="status">该活动入口即将开放</p>
    </Transition>
  </main>
</template>
