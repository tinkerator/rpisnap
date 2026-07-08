// rpc is a minimal json rpc mechanism. callbackFn(input, response) is
// called with asynchronous response data.
function rpc(input, callbackFn) {
  var x = new XMLHttpRequest();
  x.open('POST', '/rpc', true);
  x.setRequestHeader('Content-type', 'application/x-www-form-urlencoded');
  x.onreadystatechange = function() {
    if (x.readyState != 4) {
      return;
    }
    if (x.status != 200) {
      callbackFn(input, {Error: "server and client connection lost!"});
      return;
    }
    var raw;
    try {
      raw = JSON.parse(x.responseText);
    } catch (ex) {
      callbackFn(input, {
        Error: 'bad JSON (' + ex + '):' + x.responseText
      });
      return;
    }
    if (raw.Error) {
      callbackFn(input, {Error: raw.Error});
      return;
    }
    callbackFn(input, raw);
  };
  x.send('rpc=' + JSON.stringify(input));
}
