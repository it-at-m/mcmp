// Composables
import { createRouter, createWebHashHistory } from "vue-router";
import {
  routes as fileBasedRoutes,
  handleHotUpdate,
} from "vue-router/auto-routes";

import { useUserStore } from "@/stores/user";
import AppserviceView from "@/views/AppserviceView.vue";
import DatabaseView from "@/views/DatabaseView.vue";
import GreenItStatisticsView from "@/views/GreenItStatisticsView.vue";
import HilfeView from "@/views/HilfeView.vue";
import HistoryView from "@/views/HistoryView.vue";
import LoadbalancerView from "@/views/LoadbalancerView.vue";
import OpenshiftView from "@/views/OpenshiftView.vue";
import RepoView from "@/views/RepoView.vue";
import ServerView from "@/views/ServerView.vue";
import SettingsView from "@/views/SettingsView.vue";
import StorageView from "@/views/StorageView.vue";
import UnauthorizedView from "@/views/UnauthorizedView.vue";

const manualRoutes = [
  {
    path: "/",
    name: "Root",
    component: AppserviceView, // Platzhalter für den ersten Aufruf von "/"
  },
  {
    path: "/server/:id",
    name: "serverWithId",
    component: ServerView,
    props: true,
  },
  {
    path: "/green-it",
    name: "greenItStatistics",
    component: GreenItStatisticsView,
  },
  {
    path: "/appservice/:appId",
    name: "serverWithAppServiceId",
    component: AppserviceView,
    props: true,
  },
  {
    path: "/appservice",
    name: "appservice",
    component: AppserviceView,
  },
  {
    path: "/server",
    name: "server",
    component: ServerView,
  },
  {
    path: "/storage/:type/:id",
    name: "storageWithTypeAndId",
    component: StorageView,
    props: true,
  },
  {
    path: "/storage",
    name: "storage",
    component: StorageView,
  },
  {
    path: "/loadbalancer",
    name: "Loadbalancer",
    component: LoadbalancerView,
  },
  {
    path: "/loadbalancer/:id",
    name: "LoadbalancerDetail",
    component: LoadbalancerView,
  },
  {
    path: "/openshift",
    name: "Openshift",
    component: OpenshiftView,
  },
  {
    path: "/openshift/:id",
    name: "OpenshiftDetail",
    component: OpenshiftView,
  },
  {
    path: "/database",
    name: "Database",
    component: DatabaseView,
  },
  {
    path: "/repo",
    name: "Repo",
    component: RepoView,
  },
  {
    path: "/repo/:id",
    name: "RepoDetail",
    component: RepoView,
  },
  {
    path: "/help",
    name: "Hilfe",
    component: HilfeView,
  },
  {
    path: "/help/:faqId?",
    name: "HilfeProps",
    component: HilfeView,
    props: true,
  },
  {
    path: "/history",
    name: "History",
    component: HistoryView,
  },
  {
    path: "/settings",
    name: "Settings",
    component: SettingsView,
  },
  {
    path: "/unauthorized",
    name: "Unauthorized",
    component: UnauthorizedView,
  },
];

const routes = [
  ...fileBasedRoutes,
  ...manualRoutes,
  { path: "/:catchAll(.*)*", redirect: "/appservice" }, // CatchAll route
];

const history = createWebHashHistory();

const router = createRouter({
  history,
  routes,
  scrollBehavior() {
    return {
      top: 0,
      left: 0,
    };
  },
});

router.beforeEach(async (to) => {
  const userStore = useUserStore();

  if (to.path === "/") {
    if (userStore.getLoginPage === null) {
      await userStore.fetchLoginPage();
    }

    // Eventuelle Anführungszeichen vom Spring-Backend trimmen
    const target = userStore.getLoginPage?.replace(/^"|"$/g, "").trim();

    if (target && target !== "/") {
      return target;
    }
    return "/appservice"; // Fallback, falls keine Custom-Seite gesetzt ist
  }
});

if (import.meta.hot && import.meta.env.MODE !== "test") {
  handleHotUpdate(router);
}

export default router;
