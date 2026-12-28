import adapter from '@sveltejs/adapter-node'

export default {
  kit: {
    adapter: adapter(),
    paths: { base: process.env.DEMO_BASE_PATH ?? '' },
  },
}
