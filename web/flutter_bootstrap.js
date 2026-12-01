{{flutter_js}}
{{flutter_build_config}}

_flutter.loader.load({
  config: {
    // Bundle the engine's Roboto fallback with the local web app.
    fontFallbackBaseUrl: new URL('assets/assets/fonts/', document.baseURI).href,
  },
});
