import 'dart:js_interop';

@JS('URL')
extension type _BrowserUrl._(JSObject _) implements JSObject {
  external _BrowserUrl(JSString input);

  external JSString get href;
}

Uri? parseBrowserAddress(String address) {
  try {
    // Match the browser's IPv4 normalization, including forms like 127.1.
    return Uri.tryParse(_BrowserUrl(address.toJS).href.toDart);
  } catch (_) {
    return null;
  }
}

@JS('location.assign')
external void _assign(JSString address);

void openCheeseBoard(Uri address) => _assign(address.toString().toJS);

@JS('history.replaceState')
external void _replaceState(JSAny? state, JSString unused, JSString url);

String? takePairingCode() {
  final address = Uri.base;
  final parameters = Map.of(address.queryParametersAll);
  final codes = parameters.remove('pair');
  if (codes == null) return null;
  final clean = Uri(
    path: address.path,
    queryParameters: parameters.isEmpty ? null : parameters,
    fragment: address.hasFragment ? address.fragment : null,
  );
  _replaceState(null, ''.toJS, clean.toString().toJS);
  return codes.length == 1 && RegExp(r'^\d{8}$').hasMatch(codes.single)
      ? codes.single
      : null;
}
