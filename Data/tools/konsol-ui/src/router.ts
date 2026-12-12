// Hash routes (#/genel …), so Caddy needs no rewrite. The six sections with their tabs in the query
// (#/baglanti?sekme=wireguard, #/dosyalar?sekme=paylasimlar). Any other address opens Genel.
import type { Component } from "vue";
import { createRouter, createWebHashHistory } from "vue-router";
import GenelPage from "./pages/GenelPage.vue";
import IndirmePage from "./pages/IndirmePage.vue";
import GitPage from "./pages/GitPage.vue";
import FilesPage from "./pages/FilesPage.vue";
import BaglantiPage from "./pages/BaglantiPage.vue";
import SystemPage from "./pages/SystemPage.vue";
import { SECTIONS, type SectionId } from "./sections";

declare module "vue-router" {
  interface RouteMeta {
    /** The section a page belongs to (the sidebar's current entry). */
    section?: SectionId;
  }
}

const PAGES: Record<SectionId, Component> = {
  genel: GenelPage,
  indirme: IndirmePage,
  git: GitPage,
  dosyalar: FilesPage,
  baglanti: BaglantiPage,
  sistem: SystemPage,
};

export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: "/", redirect: "/genel" },
    ...SECTIONS.map((s) => ({ path: "/" + s.id, name: s.id, component: PAGES[s.id], meta: { section: s.id } })),
    { path: "/:rest(.*)*", redirect: "/genel" },
  ],
  // A new page starts at the top; a changed view of the same page (a tab, a filter) keeps the scroll.
  scrollBehavior: (to, from, saved) => saved ?? (to.path === from.path ? false : { top: 0 }),
});
