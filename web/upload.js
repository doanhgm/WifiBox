(function () {
  var list = document.getElementById("file-list");
  var snapshot = null;
  var refreshing = false;

  function refreshFiles() {
    if (!list || refreshing || document.hidden) return;
    var request = new XMLHttpRequest();
    refreshing = true;
    request.open("GET", "/files");
    request.timeout = 6000;
    request.onloadend = function () {
      refreshing = false;
      if (request.status !== 200 || request.responseText === snapshot) return;
      var current = document.activeElement;
      var focusHref = list.contains(current) ? current.getAttribute("href") : null;
      snapshot = request.responseText;
      list.innerHTML = snapshot;
      if (focusHref) {
        var links = list.getElementsByTagName("a");
        for (var i = 0; i < links.length; i += 1) {
          if (links[i].getAttribute("href") === focusHref) {
            links[i].focus();
            break;
          }
        }
      }
    };
    request.send();
  }

  if (list && window.XMLHttpRequest) {
    window.setInterval(refreshFiles, 2500);
  }

  var form = document.getElementById("upload");
  if (!form || !window.FormData || !window.XMLHttpRequest) return;
  var picker = document.getElementById("files");
  var drop = document.getElementById("drop");
  var button = document.getElementById("send");
  var progress = document.getElementById("progress");
  var result = document.getElementById("upload-result");
  var sending = false;

  function send(files) {
    if (sending || !files || !files.length) return;

    var body = new FormData();
    body.append("token", form.elements.token.value);
    for (var i = 0; i < files.length; i += 1) {
      body.append("files", files[i]);
    }

    sending = true;
    button.disabled = true;
    progress.hidden = false;
    progress.value = 0;
    result.className = "upload-result";
    result.textContent = "Đang gửi tệp…";

    var request = new XMLHttpRequest();
    request.open("POST", form.action);
    request.setRequestHeader("X-WiFiBox-Upload", "1");
    request.upload.onprogress = function (event) {
      if (event.lengthComputable) {
        progress.value = Math.round(event.loaded / event.total * 100);
        result.textContent = "Đang gửi tệp… " + progress.value + "%";
      }
    };
    request.onloadend = function () {
      sending = false;
      button.disabled = false;
      progress.hidden = true;
      var success = request.status === 200;
      result.className = success ? "upload-result" : "upload-result failure";
      result.textContent = request.responseText.trim() || "Mất kết nối trong lúc gửi tệp. Hãy thử lại.";
      if (success) form.reset();
      refreshFiles();
    };
    request.send(body);
  }

  form.addEventListener("submit", function (event) {
    if (!picker.files) return;
    event.preventDefault();
    send(picker.files);
  });

  drop.addEventListener("dragover", function (event) {
    event.preventDefault();
    drop.classList.add("drag");
  });
  drop.addEventListener("dragleave", function () {
    drop.classList.remove("drag");
  });
  drop.addEventListener("drop", function (event) {
    event.preventDefault();
    drop.classList.remove("drag");
    send(event.dataTransfer.files);
  });
})();
