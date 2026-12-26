import Link from "next/link";

export default function NotFound() {
  return (
    <div className="message-page">
      <p className="message-code">404 · nil pointer dereference</p>
      <h1>There is no page here</h1>
      <p>The address may have a typo, or the page has moved. Every chapter is listed on the home page.</p>
      <div>
        <Link className="btn btn-gold" href="/#course">See all chapters</Link>
      </div>
    </div>
  );
}
