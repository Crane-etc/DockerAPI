import { defineConfig } from 'vitepress'

// https://vitepress.dev/reference/site-config
export default defineConfig({
  srcDir: "md",
  base: "/DockerAPI/",
  
  title: "DockerAPI",
  description: "Interact with the docker registry through go using DockerAPI",
  themeConfig: {
    // https://vitepress.dev/reference/default-theme-config
    nav: [
      { text: 'Home', link: '/' },
      { text: 'Examples', link: '/Pullimage' }
    ],

    sidebar: [
      {
        text: 'Examples',
        items: [
          { text: 'Pull Image', link: '/Pullimage' },
          { text: 'Authenticating', link: '/authenticating' },
          { text: 'Extracting images', link: '/unpacking-rootfs' },
          {text: 'etcetera', link: '/etc'}
        ]
      }
    ],

    socialLinks: [
      { icon: 'github', link: 'https://github.com/vuejs/vitepress' }
    ]
  }
})
