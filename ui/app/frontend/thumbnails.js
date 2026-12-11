/* Miniaturas SVG reales (176 × 112) de las 20 plantillas de Click2Site (Frutiger Aero / Aqua) */
(function (global) {
  'use strict';

  var uid = 0;

  function chromeFrame(id, bodyBg, innerSvg) {
    return (
      '<svg class="tpl-thumb-svg" viewBox="0 0 176 112" width="176" height="112" role="img" aria-hidden="true">' +
        '<defs>' +
          '<linearGradient id="' + id + '_bar" x1="0" y1="0" x2="0" y2="1">' +
            '<stop offset="0%" stop-color="#f5f9fe"/>' +
            '<stop offset="52%" stop-color="#e1ebf6"/>' +
            '<stop offset="100%" stop-color="#d2e0f0"/>' +
          '</linearGradient>' +
          '<clipPath id="' + id + '_clip"><rect x="1" y="1" width="174" height="110" rx="6.5"/></clipPath>' +
        '</defs>' +
        '<g clip-path="url(#' + id + '_clip)">' +
          '<rect x="1" y="1" width="174" height="110" fill="' + bodyBg + '"/>' +
          innerSvg +
          '<rect x="1" y="1" width="174" height="15" fill="url(#' + id + '_bar)"/>' +
          '<line x1="1" y1="16" x2="175" y2="16" stroke="#b6cade" stroke-width="1"/>' +
          '<circle cx="9.5" cy="8.5" r="2.6" fill="#e5534b"/>' +
          '<circle cx="17.5" cy="8.5" r="2.6" fill="#f2b830"/>' +
          '<circle cx="25.5" cy="8.5" r="2.6" fill="#46b843"/>' +
        '</g>' +
        '<rect x="1" y="1" width="174" height="110" rx="6.5" fill="none" stroke="#99b3ce" stroke-width="1.3"/>' +
      '</svg>'
    );
  }

  function renderThumbnail(name) {
    var id = 'th_' + (++uid);
    switch (name) {
      case 'static':
        return chromeFrame(id, '#ffffff',
          '<rect x="1" y="16" width="174" height="18" fill="#eef4fb"/>' +
          '<rect x="10" y="23" width="44" height="4.5" rx="2.2" fill="#526a86"/>' +
          '<rect x="10" y="42" width="96" height="4.5" rx="2.2" fill="#b7c6d8"/>' +
          '<rect x="10" y="51" width="76" height="4.5" rx="2.2" fill="#ccd8e6"/>' +
          '<rect x="10" y="60" width="60" height="4.5" rx="2.2" fill="#ccd8e6"/>' +
          '<rect x="10" y="76" width="70" height="4" rx="2" fill="#a9bcd2"/>' +
          '<rect x="10" y="84" width="64" height="4" rx="2" fill="#ccd8e6"/>' +
          '<rect x="10" y="92" width="54" height="4" rx="2" fill="#ccd8e6"/>' +
          '<rect x="92" y="76" width="72" height="4" rx="2" fill="#a9bcd2"/>' +
          '<rect x="92" y="84" width="66" height="4" rx="2" fill="#ccd8e6"/>' +
          '<text x="142" y="102" font-family="ui-monospace,Consolas,monospace" font-size="14" font-weight="700" fill="#5a718c">&lt;/&gt;</text>'
        );

      case 'landing':
        return chromeFrame(id, '#ffffff',
          '<defs>' +
            '<linearGradient id="' + id + '_sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#48aaf4"/><stop offset="100%" stop-color="#bce4fd"/></linearGradient>' +
            '<linearGradient id="' + id + '_org" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#ffd06b"/><stop offset="100%" stop-color="#df670c"/></linearGradient>' +
            '<linearGradient id="' + id + '_grn" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#8ae25a"/><stop offset="100%" stop-color="#2c9f12"/></linearGradient>' +
            '<linearGradient id="' + id + '_blu" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#79c8ff"/><stop offset="100%" stop-color="#1464c2"/></linearGradient>' +
          '</defs>' +
          '<rect x="1" y="16" width="174" height="60" fill="url(#' + id + '_sky)"/>' +
          '<rect x="12" y="29" width="84" height="5.5" rx="2.7" fill="#ffffff"/>' +
          '<rect x="12" y="39" width="58" height="4.5" rx="2.2" fill="rgba(255,255,255,0.85)"/>' +
          '<rect x="12" y="54" width="46" height="12" rx="6" fill="url(#' + id + '_grn)" stroke="#23820e" stroke-width="0.9"/>' +
          '<circle cx="144" cy="44" r="15.5" fill="url(#' + id + '_org)" stroke="#ffffff" stroke-width="1.5"/>' +
          '<circle cx="32" cy="94" r="10.5" fill="url(#' + id + '_blu)"/>' +
          '<circle cx="88" cy="94" r="10.5" fill="url(#' + id + '_blu)"/>' +
          '<circle cx="144" cy="94" r="10.5" fill="url(#' + id + '_blu)"/>'
        );

      case 'link-hub':
        return chromeFrame(id, '#ffffff',
          '<defs>' +
            '<linearGradient id="' + id + '_bg" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#48a9f2"/><stop offset="60%" stop-color="#89cdf9"/><stop offset="100%" stop-color="#d5ebb8"/></linearGradient>' +
            '<linearGradient id="' + id + '_av" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#f9a152"/><stop offset="100%" stop-color="#cc367e"/></linearGradient>' +
            '<linearGradient id="' + id + '_b1" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#62b6ff"/><stop offset="100%" stop-color="#1567cc"/></linearGradient>' +
            '<linearGradient id="' + id + '_b2" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#87e258"/><stop offset="100%" stop-color="#2c9f12"/></linearGradient>' +
            '<linearGradient id="' + id + '_b3" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#ffc35d"/><stop offset="100%" stop-color="#db680a"/></linearGradient>' +
          '</defs>' +
          '<rect x="1" y="16" width="174" height="95" fill="url(#' + id + '_bg)"/>' +
          '<rect x="46" y="21" width="84" height="84" rx="9" fill="rgba(244,250,255,0.95)" stroke="#ffffff" stroke-width="1"/>' +
          '<circle cx="88" cy="36" r="9.5" fill="url(#' + id + '_av)" stroke="#ffffff" stroke-width="1.5"/>' +
          '<rect x="57" y="51" width="62" height="9.5" rx="4.7" fill="url(#' + id + '_b1)"/>' +
          '<rect x="57" y="64" width="62" height="9.5" rx="4.7" fill="url(#' + id + '_b2)"/>' +
          '<rect x="57" y="77" width="62" height="9.5" rx="4.7" fill="url(#' + id + '_b3)"/>' +
          '<rect x="57" y="90" width="62" height="8.5" rx="4.2" fill="#e5edf7" stroke="#b6c8de" stroke-width="0.8"/>'
        );

      case 'file-gallery':
        return chromeFrame(id, '#ffffff',
          '<rect x="1" y="16" width="44" height="95" fill="#e8f0f9"/>' +
          '<line x1="45" y1="16" x2="45" y2="111" stroke="#c5d6ea" stroke-width="1"/>' +
          '<rect x="9" y="26" width="26" height="4" rx="2" fill="#7c96b4"/>' +
          '<rect x="9" y="36" width="19" height="4" rx="2" fill="#9fb5ce"/>' +
          '<rect x="9" y="46" width="24" height="4" rx="2" fill="#9fb5ce"/>' +
          '<rect x="56" y="26" width="33" height="33" rx="6" fill="#c7e2fc" stroke="#8ab9ea" stroke-width="1"/>' +
          '<rect x="96" y="26" width="33" height="33" rx="6" fill="#ffd9a8" stroke="#e2a866" stroke-width="1"/>' +
          '<rect x="136" y="26" width="32" height="33" rx="6" fill="#cbf2be" stroke="#85c879" stroke-width="1"/>' +
          '<rect x="56" y="67" width="33" height="33" rx="6" fill="#fcc7d9" stroke="#df8fad" stroke-width="1"/>' +
          '<rect x="96" y="67" width="33" height="33" rx="6" fill="#e6edf5" stroke="#b4c5d9" stroke-width="1"/>' +
          '<rect x="136" y="67" width="32" height="33" rx="6" fill="#c7e2fc" stroke="#8ab9ea" stroke-width="1"/>'
        );

      case 'photo-wall':
        return chromeFrame(id, '#eef4fb',
          '<defs>' +
            '<linearGradient id="' + id + '_p2" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#ffa857"/><stop offset="100%" stop-color="#c9357e"/></linearGradient>' +
            '<linearGradient id="' + id + '_p4" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#75c5fa"/><stop offset="100%" stop-color="#58b96a"/></linearGradient>' +
          '</defs>' +
          '<g transform="translate(8 36) rotate(-5)">' +
            '<rect width="36" height="42" rx="1.5" fill="#ffffff" stroke="#c3d3e4" stroke-width="0.9"/>' +
            '<rect x="3" y="3" width="30" height="14" fill="#82c9fa"/><rect x="3" y="17" width="30" height="14" fill="#327c44"/>' +
          '</g>' +
          '<g transform="translate(49 38) rotate(3)">' +
            '<rect width="36" height="42" rx="1.5" fill="#ffffff" stroke="#c3d3e4" stroke-width="0.9"/>' +
            '<rect x="3" y="3" width="30" height="28" fill="url(#' + id + '_p2)"/>' +
          '</g>' +
          '<g transform="translate(91 34) rotate(-2)">' +
            '<rect width="36" height="42" rx="1.5" fill="#ffffff" stroke="#c3d3e4" stroke-width="0.9"/>' +
            '<rect x="3" y="3" width="30" height="14" fill="#cfe4fa"/><rect x="3" y="17" width="30" height="14" fill="#527296"/>' +
          '</g>' +
          '<g transform="translate(132 37) rotate(4)">' +
            '<rect width="36" height="42" rx="1.5" fill="#ffffff" stroke="#c3d3e4" stroke-width="0.9"/>' +
            '<rect x="3" y="3" width="30" height="28" fill="url(#' + id + '_p4)"/>' +
          '</g>'
        );

      case 'audio-player':
        return chromeFrame(id, '#eef3f9',
          '<defs>' +
            '<linearGradient id="' + id + '_cv" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="#fa9f4f"/><stop offset="100%" stop-color="#cc3580"/></linearGradient>' +
            '<linearGradient id="' + id + '_pg" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#8ef05d"/><stop offset="100%" stop-color="#35aa18"/></linearGradient>' +
          '</defs>' +
          '<rect x="10" y="27" width="56" height="56" rx="6" fill="url(#' + id + '_cv)" stroke="#ffffff" stroke-width="1"/>' +
          '<rect x="74" y="30" width="38" height="8" rx="4" fill="url(#' + id + '_pg)"/>' +
          '<rect x="74" y="45" width="91" height="35" rx="5" fill="#0b1f0f" stroke="#2c4430" stroke-width="1"/>' +
          '<rect x="80" y="64" width="4.5" height="12" rx="1" fill="#89f04c"/>' +
          '<rect x="87" y="57" width="4.5" height="19" rx="1" fill="#89f04c"/>' +
          '<rect x="94" y="61" width="4.5" height="15" rx="1" fill="#89f04c"/>' +
          '<rect x="101" y="51" width="4.5" height="25" rx="1" fill="#b4ff62"/>' +
          '<rect x="108" y="58" width="4.5" height="18" rx="1" fill="#89f04c"/>' +
          '<rect x="115" y="65" width="4.5" height="11" rx="1" fill="#89f04c"/>' +
          '<rect x="122" y="53" width="4.5" height="23" rx="1" fill="#b4ff62"/>' +
          '<rect x="129" y="59" width="4.5" height="17" rx="1" fill="#89f04c"/>' +
          '<rect x="136" y="66" width="4.5" height="10" rx="1" fill="#89f04c"/>' +
          '<rect x="143" y="55" width="4.5" height="21" rx="1" fill="#89f04c"/>' +
          '<rect x="150" y="62" width="4.5" height="14" rx="1" fill="#89f04c"/>' +
          '<rect x="157" y="57" width="4.5" height="19" rx="1" fill="#89f04c"/>' +
          '<rect x="10" y="92" width="155" height="5" rx="2.5" fill="#d3dfed"/>' +
          '<rect x="10" y="101" width="132" height="5" rx="2.5" fill="#dde7f3"/>'
        );

      case 'before-after':
        return chromeFrame(id, '#ffffff',
          '<defs>' +
            '<linearGradient id="' + id + '_l" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#c4cbd4"/><stop offset="100%" stop-color="#697486"/></linearGradient>' +
            '<linearGradient id="' + id + '_r" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#ffa556"/><stop offset="55%" stop-color="#d63d7d"/><stop offset="100%" stop-color="#3f4a8a"/></linearGradient>' +
            '<linearGradient id="' + id + '_k" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#76c5ff"/><stop offset="100%" stop-color="#1365c9"/></linearGradient>' +
          '</defs>' +
          '<rect x="1" y="16" width="87" height="95" fill="url(#' + id + '_l)"/>' +
          '<rect x="88" y="16" width="87" height="95" fill="url(#' + id + '_r)"/>' +
          '<line x1="88" y1="16" x2="88" y2="111" stroke="#ffffff" stroke-width="2.2"/>' +
          '<circle cx="88" cy="63" r="10.5" fill="url(#' + id + '_k)" stroke="#ffffff" stroke-width="2"/>'
        );

      case 'docs':
        return chromeFrame(id, '#ffffff',
          '<defs><linearGradient id="' + id + '_hd" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#3a9bf0"/><stop offset="100%" stop-color="#0e50a6"/></linearGradient></defs>' +
          '<rect x="1" y="16" width="174" height="14" fill="url(#' + id + '_hd)"/>' +
          '<rect x="1" y="30" width="44" height="81" fill="#e8f0f9"/>' +
          '<line x1="45" y1="30" x2="45" y2="111" stroke="#c5d6ea" stroke-width="1"/>' +
          '<rect x="8" y="38" width="24" height="4" rx="2" fill="#829cb8"/>' +
          '<rect x="8" y="47" width="28" height="4" rx="2" fill="#6397d4"/>' +
          '<rect x="8" y="56" width="20" height="4" rx="2" fill="#9fb5ce"/>' +
          '<rect x="8" y="65" width="25" height="4" rx="2" fill="#9fb5ce"/>' +
          '<rect x="54" y="38" width="56" height="5.5" rx="2.7" fill="#17447a"/>' +
          '<rect x="54" y="48" width="108" height="3.8" rx="1.9" fill="#c2d2e3"/>' +
          '<rect x="54" y="55" width="96" height="3.8" rx="1.9" fill="#d1deec"/>' +
          '<rect x="54" y="65" width="110" height="23" rx="5" fill="#0d2b54"/>' +
          '<rect x="61" y="72" width="66" height="3.2" rx="1.6" fill="#7fc5ff"/>' +
          '<rect x="61" y="79" width="46" height="3.2" rx="1.6" fill="#b4d9ff"/>' +
          '<rect x="54" y="95" width="38" height="9" rx="4.5" fill="#2b8ced"/>'
        );

      case 'slides':
        return chromeFrame(id, '#0d1e3b',
          '<defs><linearGradient id="' + id + '_pg" x1="0" y1="0" x2="1" y2="0"><stop offset="0%" stop-color="#87e85a"/><stop offset="100%" stop-color="#33a818"/></linearGradient></defs>' +
          '<rect x="20" y="27" width="136" height="63" rx="7" fill="#f7fbff" stroke="#ffffff" stroke-width="1"/>' +
          '<rect x="30" y="37" width="70" height="5.5" rx="2.7" fill="#184378"/>' +
          '<rect x="30" y="48" width="56" height="4" rx="2" fill="#a8bad0"/>' +
          '<rect x="30" y="56" width="68" height="4" rx="2" fill="#b7c6d8"/>' +
          '<rect x="30" y="64" width="48" height="4" rx="2" fill="#b7c6d8"/>' +
          '<rect x="34" y="99" width="108" height="4.5" rx="2.2" fill="rgba(255,255,255,0.22)"/>' +
          '<rect x="34" y="99" width="52" height="4.5" rx="2.2" fill="url(#' + id + '_pg)"/>'
        );

      case 'changelog':
        return chromeFrame(id, '#ffffff',
          '<defs><linearGradient id="' + id + '_hd" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#3a9bf0"/><stop offset="100%" stop-color="#0e50a6"/></linearGradient></defs>' +
          '<rect x="1" y="16" width="174" height="14" fill="url(#' + id + '_hd)"/>' +
          '<g transform="translate(10 38)">' +
            '<rect width="20" height="19" rx="3" fill="#ffffff" stroke="#c3cdd9" stroke-width="0.9"/>' +
            '<rect width="20" height="6" rx="2" fill="#d93b29"/>' +
            '<rect x="28" y="2" width="76" height="4.2" rx="2.1" fill="#2d7cd6"/>' +
            '<rect x="28" y="10" width="124" height="3.2" rx="1.6" fill="#cad7e6"/>' +
            '<rect x="28" y="16" width="98" height="3.2" rx="1.6" fill="#d8e3ef"/>' +
          '</g>' +
          '<g transform="translate(10 63)">' +
            '<rect width="20" height="19" rx="3" fill="#ffffff" stroke="#c3cdd9" stroke-width="0.9"/>' +
            '<rect width="20" height="6" rx="2" fill="#d93b29"/>' +
            '<rect x="28" y="2" width="84" height="4.2" rx="2.1" fill="#2d7cd6"/>' +
            '<rect x="28" y="10" width="118" height="3.2" rx="1.6" fill="#cad7e6"/>' +
            '<rect x="28" y="16" width="86" height="3.2" rx="1.6" fill="#d8e3ef"/>' +
          '</g>' +
          '<g transform="translate(10 88)">' +
            '<rect width="20" height="18" rx="3" fill="#ffffff" stroke="#c3cdd9" stroke-width="0.9"/>' +
            '<rect width="20" height="6" rx="2" fill="#d93b29"/>' +
            '<rect x="28" y="2" width="66" height="4.2" rx="2.1" fill="#2d7cd6"/>' +
            '<rect x="28" y="10" width="114" height="3.2" rx="1.6" fill="#cad7e6"/>' +
          '</g>'
        );

      case 'kanban':
        return chromeFrame(id, '#b78858',
          '<rect x="9" y="25" width="47" height="22" rx="1.5" fill="#fff49c"/>' +
          '<rect x="9" y="52" width="47" height="22" rx="1.5" fill="#ffd1dc"/>' +
          '<rect x="9" y="79" width="47" height="22" rx="1.5" fill="#fff49c"/>' +
          '<rect x="64" y="25" width="47" height="22" rx="1.5" fill="#c7ebff"/>' +
          '<rect x="64" y="52" width="47" height="22" rx="1.5" fill="#fff49c"/>' +
          '<rect x="119" y="25" width="47" height="22" rx="1.5" fill="#d3f2be"/>' +
          '<rect x="119" y="52" width="47" height="22" rx="1.5" fill="#d3f2be"/>' +
          '<rect x="119" y="79" width="47" height="22" rx="1.5" fill="#d3f2be"/>'
        );

      case 'data-explorer':
        return chromeFrame(id, '#f2f6fb',
          '<rect x="8" y="23" width="37" height="16" rx="4" fill="#ffffff" stroke="#c5d6ea" stroke-width="0.9"/>' +
          '<rect x="49" y="23" width="37" height="16" rx="4" fill="#ffffff" stroke="#c5d6ea" stroke-width="0.9"/>' +
          '<rect x="90" y="23" width="37" height="16" rx="4" fill="#ffffff" stroke="#c5d6ea" stroke-width="0.9"/>' +
          '<rect x="131" y="23" width="37" height="16" rx="4" fill="#ffffff" stroke="#c5d6ea" stroke-width="0.9"/>' +
          '<rect x="8" y="45" width="90" height="58" rx="4" fill="#ffffff" stroke="#c5d6ea" stroke-width="0.9"/>' +
          '<rect x="11" y="49" width="84" height="9" rx="2" fill="#e2ecf7"/>' +
          '<rect x="11" y="63" width="84" height="7" rx="1.5" fill="#edf3fa"/>' +
          '<rect x="11" y="75" width="84" height="7" rx="1.5" fill="#edf3fa"/>' +
          '<rect x="11" y="87" width="84" height="7" rx="1.5" fill="#edf3fa"/>' +
          '<rect x="104" y="45" width="64" height="58" rx="4" fill="#ffffff" stroke="#c5d6ea" stroke-width="0.9"/>' +
          '<rect x="111" y="72" width="7.5" height="25" rx="1.5" fill="#2b8ced"/>' +
          '<rect x="121" y="80" width="7.5" height="17" rx="1.5" fill="#2b8ced"/>' +
          '<rect x="131" y="59" width="7.5" height="38" rx="1.5" fill="#1b6ec2"/>' +
          '<rect x="141" y="75" width="7.5" height="22" rx="1.5" fill="#2b8ced"/>' +
          '<rect x="151" y="84" width="7.5" height="13" rx="1.5" fill="#46a4fa"/>' +
          '<rect x="160" y="77" width="5.5" height="20" rx="1.5" fill="#2b8ced"/>'
        );

      case 'notebook-viewer':
        return chromeFrame(id, '#ffffff',
          '<rect x="1" y="16" width="36" height="95" fill="#e8f0f9"/>' +
          '<line x1="37" y1="16" x2="37" y2="111" stroke="#c5d6ea" stroke-width="1"/>' +
          '<rect x="8" y="26" width="21" height="4" rx="2" fill="#7c96b4"/>' +
          '<rect x="8" y="35" width="16" height="4" rx="2" fill="#9fb5ce"/>' +
          '<rect x="8" y="44" width="19" height="4" rx="2" fill="#9fb5ce"/>' +
          '<rect x="46" y="23" width="120" height="17" rx="4" fill="#f3f7fc" stroke="#c5d6ea" stroke-width="0.9"/>' +
          '<rect x="52" y="27" width="64" height="3" rx="1.5" fill="#637b3b"/>' +
          '<rect x="52" y="33" width="52" height="3" rx="1.5" fill="#7a8fa8"/>' +
          '<rect x="46" y="45" width="72" height="19" rx="3" fill="#ffffff" stroke="#c5d6ea" stroke-width="0.9"/>' +
          '<rect x="50" y="49" width="64" height="3" rx="1.5" fill="#95acc7"/>' +
          '<rect x="50" y="55" width="50" height="3" rx="1.5" fill="#c7d5e5"/>' +
          '<rect x="46" y="69" width="120" height="34" rx="4" fill="#ffffff" stroke="#c5d6ea" stroke-width="0.9"/>' +
          '<polyline points="54,96 76,88 96,91 118,80 138,83 158,74" fill="none" stroke="#1b6ec2" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>'
        );

      case 'code-viewer':
        return chromeFrame(id, '#ffffff',
          '<rect x="1" y="16" width="44" height="95" fill="#e8f0f9"/>' +
          '<line x1="45" y1="16" x2="45" y2="111" stroke="#c5d6ea" stroke-width="1"/>' +
          '<rect x="8" y="26" width="25" height="4" rx="2" fill="#6a89ac"/>' +
          '<rect x="12" y="35" width="22" height="4" rx="2" fill="#9bb2cc"/>' +
          '<rect x="12" y="44" width="26" height="4" rx="2" fill="#5e9ce0"/>' +
          '<rect x="12" y="53" width="20" height="4" rx="2" fill="#9bb2cc"/>' +
          '<rect x="54" y="27" width="32" height="3.8" rx="1.9" fill="#8b3fb8"/>' +
          '<rect x="54" y="35" width="56" height="3.8" rx="1.9" fill="#b7c6d8"/>' +
          '<rect x="54" y="43" width="68" height="3.8" rx="1.9" fill="#b42a4c"/>' +
          '<rect x="54" y="51" width="48" height="3.8" rx="1.9" fill="#5a7696"/>' +
          '<rect x="54" y="59" width="60" height="3.8" rx="1.9" fill="#8b3fb8"/>' +
          '<rect x="46" y="71" width="128" height="40" fill="#eef4fb"/>' +
          '<line x1="46" y1="71" x2="174" y2="71" stroke="#c5d6ea" stroke-width="1"/>' +
          '<rect x="54" y="79" width="112" height="24" rx="5" fill="#ffffff" stroke="#c5d6ea" stroke-width="0.9"/>' +
          '<rect x="60" y="87" width="32" height="9" rx="4.5" fill="#2b8ced"/>'
        );

      case 'api-docs':
        return chromeFrame(id, '#ffffff',
          '<rect x="1" y="16" width="54" height="95" fill="#e8f0f9"/>' +
          '<line x1="55" y1="16" x2="55" y2="111" stroke="#c5d6ea" stroke-width="1"/>' +
          '<rect x="7" y="25" width="16" height="7" rx="2" fill="#2c9f12"/><rect x="26" y="26.5" width="22" height="3.5" rx="1.7" fill="#8ba3be"/>' +
          '<rect x="7" y="38" width="16" height="7" rx="2" fill="#2c9f12"/><rect x="26" y="39.5" width="22" height="3.5" rx="1.7" fill="#8ba3be"/>' +
          '<rect x="7" y="51" width="16" height="7" rx="2" fill="#1e75d6"/><rect x="26" y="52.5" width="22" height="3.5" rx="1.7" fill="#8ba3be"/>' +
          '<rect x="7" y="64" width="16" height="7" rx="2" fill="#d43528"/><rect x="26" y="65.5" width="22" height="3.5" rx="1.7" fill="#8ba3be"/>' +
          '<rect x="7" y="77" width="16" height="7" rx="2" fill="#2b8ced"/><rect x="26" y="78.5" width="22" height="3.5" rx="1.7" fill="#8ba3be"/>' +
          '<rect x="64" y="25" width="50" height="8.5" rx="2.5" fill="#2c9f12"/>' +
          '<rect x="64" y="40" width="100" height="4" rx="2" fill="#c3d2e3"/>' +
          '<rect x="64" y="48" width="84" height="4" rx="2" fill="#d2dfed"/>' +
          '<rect x="64" y="62" width="102" height="30" rx="5" fill="#0d2b54"/>' +
          '<rect x="72" y="72" width="70" height="3.5" rx="1.7" fill="#7fc5ff"/>' +
          '<rect x="72" y="80" width="44" height="3.5" rx="1.7" fill="#b4d9ff"/>'
        );

      case 'sqlite-studio':
        return chromeFrame(id, '#ffffff',
          '<rect x="1" y="16" width="44" height="95" fill="#e8f0f9"/>' +
          '<line x1="45" y1="16" x2="45" y2="111" stroke="#c5d6ea" stroke-width="1"/>' +
          '<rect x="8" y="26" width="26" height="4" rx="2" fill="#6397d4"/>' +
          '<rect x="8" y="36" width="22" height="4" rx="2" fill="#9fb5ce"/>' +
          '<rect x="8" y="46" width="25" height="4" rx="2" fill="#9fb5ce"/>' +
          '<rect x="54" y="23" width="114" height="12" rx="3" fill="#fff5b8" stroke="#e0c453" stroke-width="0.9"/>' +
          '<rect x="54" y="40" width="84" height="12" rx="3.5" fill="#ffffff" stroke="#b6cade" stroke-width="0.9"/>' +
          '<rect x="142" y="40" width="26" height="12" rx="6" fill="#46c025" stroke="#23820e" stroke-width="0.8"/>' +
          '<rect x="54" y="59" width="114" height="44" rx="4" fill="#ffffff" stroke="#c5d6ea" stroke-width="0.9"/>' +
          '<rect x="55" y="60" width="112" height="9" fill="#e2ecf7"/>' +
          '<rect x="55" y="75" width="112" height="8" fill="#f3f7fc"/>' +
          '<rect x="55" y="89" width="112" height="8" fill="#f3f7fc"/>'
        );

      case '3d-viewer':
        return chromeFrame(id, '#0d2042',
          '<defs>' +
            '<radialGradient id="' + id + '_bg" cx="50%" cy="45%" r="60%"><stop offset="0%" stop-color="#27508f"/><stop offset="100%" stop-color="#0a162e"/></radialGradient>' +
            '<linearGradient id="' + id + '_top" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#d4edff"/><stop offset="100%" stop-color="#7ec4fc"/></linearGradient>' +
          '</defs>' +
          '<rect x="1" y="16" width="174" height="95" fill="url(#' + id + '_bg)"/>' +
          '<g stroke="rgba(120,180,255,0.28)" stroke-width="0.7">' +
            '<line x1="1" y1="88" x2="175" y2="88"/><line x1="1" y1="96" x2="175" y2="96"/><line x1="1" y1="104" x2="175" y2="104"/>' +
            '<line x1="40" y1="84" x2="16" y2="111"/><line x1="72" y1="84" x2="64" y2="111"/><line x1="104" y1="84" x2="112" y2="111"/><line x1="136" y1="84" x2="160" y2="111"/>' +
          '</g>' +
          '<rect x="9" y="23" width="36" height="28" rx="5" fill="rgba(224,234,247,0.85)"/>' +
          '<polygon points="88,33 108,44 88,55 68,44" fill="url(#' + id + '_top)" stroke="#ffffff" stroke-width="1"/>' +
          '<polygon points="68,44 88,55 88,78 68,67" fill="#5da8ec" stroke="#ffffff" stroke-width="1"/>' +
          '<polygon points="108,44 88,55 88,78 108,67" fill="#1e63b6" stroke="#ffffff" stroke-width="1"/>' +
          '<rect x="46" y="96" width="84" height="9" rx="4.5" fill="rgba(235,243,252,0.92)"/>'
        );

      case 'wasm-games':
        return chromeFrame(id, '#0d1d3b',
          '<defs>' +
            '<linearGradient id="' + id + '_g1" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#513c9e"/><stop offset="100%" stop-color="#312468"/></linearGradient>' +
            '<linearGradient id="' + id + '_g2" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#2e8e20"/><stop offset="100%" stop-color="#175210"/></linearGradient>' +
            '<linearGradient id="' + id + '_g3" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#f59a4a"/><stop offset="100%" stop-color="#c94f1e"/></linearGradient>' +
            '<linearGradient id="' + id + '_g4" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#3a91e8"/><stop offset="100%" stop-color="#174e98"/></linearGradient>' +
          '</defs>' +
          '<rect x="11" y="24" width="74" height="39" rx="6" fill="#1a2f58" stroke="#3c5e94" stroke-width="1"/>' +
          '<rect x="15" y="28" width="66" height="22" rx="4" fill="url(#' + id + '_g1)"/>' +
          '<rect x="28" y="54" width="40" height="5.5" rx="2.7" fill="#46c225"/>' +
          '<rect x="91" y="24" width="74" height="39" rx="6" fill="#1a2f58" stroke="#3c5e94" stroke-width="1"/>' +
          '<rect x="95" y="28" width="66" height="22" rx="4" fill="url(#' + id + '_g2)"/>' +
          '<rect x="108" y="54" width="40" height="5.5" rx="2.7" fill="#46c225"/>' +
          '<rect x="11" y="68" width="74" height="37" rx="6" fill="#1a2f58" stroke="#3c5e94" stroke-width="1"/>' +
          '<rect x="15" y="72" width="66" height="20" rx="4" fill="url(#' + id + '_g3)"/>' +
          '<rect x="28" y="96" width="40" height="5.5" rx="2.7" fill="#46c225"/>' +
          '<rect x="91" y="68" width="74" height="37" rx="6" fill="#1a2f58" stroke="#3c5e94" stroke-width="1"/>' +
          '<rect x="95" y="72" width="66" height="20" rx="4" fill="url(#' + id + '_g4)"/>' +
          '<rect x="108" y="96" width="40" height="5.5" rx="2.7" fill="#46c225"/>'
        );

      case 'retro-emulator':
        return chromeFrame(id, '#150f2c',
          '<defs><linearGradient id="' + id + '_sh" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#b796f6"/><stop offset="50%" stop-color="#7c52db"/><stop offset="100%" stop-color="#6b40cf"/></linearGradient></defs>' +
          '<rect x="10" y="25" width="156" height="78" rx="18" fill="url(#' + id + '_sh)" stroke="#dfd2ff" stroke-width="1.3"/>' +
          '<rect x="25" y="51" width="8" height="24" rx="2" fill="#211b30"/>' +
          '<rect x="17" y="59" width="24" height="8" rx="2" fill="#211b30"/>' +
          '<rect x="52" y="34" width="72" height="54" rx="6" fill="#1e1a2b"/>' +
          '<rect x="57" y="39" width="62" height="44" rx="2.5" fill="#97bc0e"/>' +
          '<rect x="57" y="75" width="62" height="8" fill="#325617"/>' +
          '<circle cx="139" cy="68" r="7" fill="#e5502c" stroke="#ffb396" stroke-width="0.9"/>' +
          '<circle cx="154" cy="59" r="7" fill="#e5502c" stroke="#ffb396" stroke-width="0.9"/>'
        );

      case 'app-bundle':
        return chromeFrame(id, '#eef4fb',
          '<rect x="8" y="23" width="50" height="80" rx="5" fill="#ffffff" stroke="#c5d6ea" stroke-width="0.9"/>' +
          '<rect x="9" y="24" width="48" height="10" rx="4" fill="#e2ecf7"/>' +
          '<rect x="14" y="42" width="34" height="3.8" rx="1.9" fill="#9fb5ce"/>' +
          '<rect x="14" y="50" width="38" height="3.8" rx="1.9" fill="#c3d2e3"/>' +
          '<rect x="14" y="58" width="28" height="3.8" rx="1.9" fill="#c3d2e3"/>' +
          '<rect x="63" y="23" width="50" height="80" rx="5" fill="#ffffff" stroke="#c5d6ea" stroke-width="0.9"/>' +
          '<rect x="64" y="24" width="48" height="10" rx="4" fill="#e2ecf7"/>' +
          '<rect x="69" y="41" width="38" height="4.5" rx="2.2" fill="#2b8ced"/>' +
          '<rect x="69" y="52" width="38" height="3.8" rx="1.9" fill="#b7c6d8"/>' +
          '<rect x="69" y="60" width="32" height="3.8" rx="1.9" fill="#ccd8e6"/>' +
          '<rect x="69" y="68" width="36" height="3.8" rx="1.9" fill="#ccd8e6"/>' +
          '<rect x="118" y="23" width="50" height="80" rx="5" fill="#ffffff" stroke="#c5d6ea" stroke-width="0.9"/>' +
          '<rect x="119" y="24" width="48" height="10" rx="4" fill="#e2ecf7"/>' +
          '<circle cx="151" cy="48" r="2.2" fill="#17447a"/>' +
          '<line x1="151" y1="48" x2="140" y2="82" stroke="#2c4460" stroke-width="1.8"/>' +
          '<circle cx="140" cy="84" r="6.5" fill="#f3861e" stroke="#b55205" stroke-width="0.8"/>'
        );

      default:
        return chromeFrame(id, '#ffffff',
          '<rect x="12" y="28" width="90" height="6" rx="3" fill="#2b8ced"/>' +
          '<rect x="12" y="42" width="140" height="5" rx="2.5" fill="#ccd8e6"/>' +
          '<rect x="12" y="54" width="110" height="5" rx="2.5" fill="#dce6f2"/>'
        );
    }
  }

  global.P2SThumbnails = {
    render: renderThumbnail
  };
})(window);
