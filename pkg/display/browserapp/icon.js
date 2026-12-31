(() => {
  const found = [];
  for (const link of document.querySelectorAll('link[rel~="icon"], link[rel^="apple-touch-icon"]')) {
    if (/svg/i.test(link.type) || /\.svg(\?|$)/i.test(link.href)) continue;
    const usual = link.rel.startsWith("apple") ? 180 : 16;
    found.push({ href: link.href, side: parseInt(link.getAttribute("sizes")) || usual });
  }
  found.sort((a, b) => b.side - a.side);
  return (found.find((i) => i.side <= 256) || found[0])?.href || "";
})()
