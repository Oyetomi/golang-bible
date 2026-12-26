import { useSyncExternalStore } from "react";

const subscribe = () => () => {};

/** False while the page is the server's HTML, true once React has taken over.
 *
 *  Use it for elements that change themselves, such as <codapi-snippet>, which
 *  adds a toolbar as soon as it is on the page. Rendered by the server, it would
 *  change before React compares the HTML, and React would then throw away the
 *  whole chapter and build it again in the browser. */
export function useMounted() {
  return useSyncExternalStore(subscribe, () => true, () => false);
}
