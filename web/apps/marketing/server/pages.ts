// The public site's pages: their words, and where their live parts go.
import { html } from '@gyral/core';
import type { Page } from './site.ts';

export const home: Page = {
  title: 'Open Pool: earn ETH with your GPU on Livepeer',
  nav: 'Home',
  description: 'Connect a GPU server to Open Pool, serve AI and video work on Livepeer, and get a share of what the pool earns, paid in ETH every week.',
  body: () => html`
    <h1>Put your GPU to work on Livepeer, and get paid in ETH</h1>
    <p class="lead">
      Open Pool runs a Livepeer orchestrator, and its members’ GPU servers do the work. You connect a server with one command;
      the pool sends it AI and video jobs, tests it, and keeps it in rotation while it answers well. Each week, what the
      orchestrator earned is shared among the members by what their servers served, less the operator’s commission, and
      paid to their wallets in ETH.
    </p>
    <p class="cta"><a href="/join/">Join the pool</a> <a href="/how-it-works/">See how it works</a></p>
    <section aria-labelledby="regions">
      <h2 id="regions">What each region pays</h2>
      <p>The pool runs in more than one region. Each has its own servers, its own week’s pot and its own commission.</p>
      <pool-facts></pool-facts>
    </section>
  `,
};

export const howItWorks: Page = {
  title: 'How it works',
  nav: 'How it works',
  description: 'How Open Pool members apply, connect a server, serve work and are paid each week.',
  body: () => html`
    <h1>How Open Pool works</h1>
    <ol class="steps">
      <li><strong>Apply.</strong> Sign in on the member site with your Ethereum wallet, name your servers and their GPUs, and sign the terms. The address you sign with is where you are paid, and it never changes.</li>
      <li><strong>Be approved.</strong> The operator reads your application and chooses what each server runs: the deployments the pool needs, such as a language model or a video pipeline.</li>
      <li><strong>Connect.</strong> The member site gives each server a credential and the command that starts the fleet agent. The agent dials out to the pool; you open no ports.</li>
      <li><strong>Serve.</strong> The pool tests each deployment on your server. While it passes, it is in rotation and takes work; when it fails, it is taken out until it passes again.</li>
      <li><strong>Get paid.</strong> Each week, your share of what the pool earned is paid to your wallet.</li>
    </ol>
    <section aria-labelledby="pay">
      <h2 id="pay">How a week is paid</h2>
      <p>
        A week runs from Monday, 00:00 UTC. When it ends, its pot is what the pool’s orchestrator redeemed in tickets that
        week. The operator keeps the commission; the rest is shared by what each member’s servers served that week, valued
        at the operator’s prices.
      </p>
      <p class="example">
        For example: a week’s pot is 1 ETH and the commission is 15%. 0.85 ETH is shared. Your servers served $20 of the
        week’s $100, so your share is a fifth: 0.17 ETH.
      </p>
      <p>The operator approves each week’s payout, line by line; the pool then sends each payment once, on chain.</p>
      <pool-facts></pool-facts>
    </section>
  `,
};

export const deployments: Page = {
  title: 'Deployments and prices',
  nav: 'Deployments',
  description: 'What Open Pool’s servers serve in each region, at what price, and how many servers serve each now.',
  body: () => html`
    <h1>Deployments and prices</h1>
    <p>
      A deployment is one app the pool serves: a model or a pipeline, in a container, on the GPUs a server gives it. Its
      price is what the pool charges for it, per request or per hour of a session; it is also what values each member’s
      share of the week.
    </p>
    <pool-deployments></pool-deployments>
  `,
};

export const leaderboard: Page = {
  title: 'Leaderboard',
  nav: 'Leaderboard',
  description: 'Open Pool’s members ranked by what the pool paid them, across every region.',
  body: () => html`
    <h1>Leaderboard</h1>
    <p>Members ranked by what the pool’s closed weeks pay them, added up across the regions they serve in.</p>
    <pool-leaderboard></pool-leaderboard>
  `,
};

export const terms: Page = {
  title: 'Terms',
  nav: 'Terms',
  description: 'The terms of service Open Pool’s members accept: the whole pool’s, and each region’s own.',
  body: () => html`
    <h1>Terms of service</h1>
    <p>
      Applicants sign the terms in force when they apply: the whole pool’s, and the region’s own if it has any. A new
      version applies to those who apply after it is published.
    </p>
    <pool-terms></pool-terms>
  `,
};

/** Questions about connecting a server, one open at a time. */
const questions: readonly (readonly [string, string])[] = [
  ['Which ports do I open?', 'None. The fleet agent dials out to the pool’s relays over QUIC, or over TCP port 443 where UDP is blocked, and the work comes back through that tunnel.'],
  ['What does my server run?', 'What the operator assigns it when they approve it. The fleet agent starts each deployment’s container with Docker; you do not choose or update them yourself.'],
  ['How is my server tested?', 'The pool’s relays send each deployment on your server its test, again and again. Passing keeps it in rotation; failing takes it out until it passes enough times in a row.'],
  ['My server is out of rotation. Why?', 'It failed its tests, the operator holds it out, or it is being retired. The member site shows each deployment’s rotation and its latest tests, with what went wrong.'],
  ['Why does the agent run as root?', 'It starts your deployments’ containers through Docker’s socket, which gives root on the machine anyway. Run it on a server that does only this.'],
];

export const connect: Page = {
  title: 'Connect a server',
  nav: 'Connect a server',
  description: 'What a GPU server needs to serve Open Pool, and how to connect it with one command.',
  body: () => html`
    <h1>Connect a server</h1>
    <section aria-labelledby="needs">
      <h2 id="needs">What a server needs</h2>
      <ul>
        <li>One or more NVIDIA GPUs, with their driver and the NVIDIA Container Toolkit.</li>
        <li>Docker.</li>
        <li>A connection to the internet. It needs no open port and no public address.</li>
      </ul>
    </section>
    <section aria-labelledby="how">
      <h2 id="how">How to connect it</h2>
      <ol>
        <li>Apply on the member site, naming the server and its GPUs. <a href="/join/">Join the pool</a>.</li>
        <li>Once the operator approves it, open the member site’s Servers page and take the server’s credential. It is shown once, with the one command that starts the fleet agent with it.</li>
        <li>Run that command on the server. The member site then shows it connected, and the tests it passes.</li>
      </ol>
    </section>
    <section aria-labelledby="questions">
      <h2 id="questions">Questions</h2>
      ${questions.map(([q, a]) => html`<details name="questions"><summary>${q}</summary><p>${a}</p></details>`)}
    </section>
  `,
};

export const join: Page = {
  title: 'Join',
  nav: 'Join',
  description: 'Apply to Open Pool with your Ethereum wallet and your GPU servers.',
  body: (config) => html`
    <h1>Join Open Pool</h1>
    <p>You need an Ethereum wallet in your browser, such as MetaMask, and a GPU server that can run Docker.</p>
    <ol>
      <li>On the member site, sign in with your wallet. It costs nothing and sends no transaction.</li>
      <li>Choose a region, read its terms, and name your servers and their GPUs.</li>
      <li>Sign the application. The operator decides, and the member site shows you when they have.</li>
    </ol>
    <p class="cta"><a href=${`${config.member_site.replace(/\/+$/, '')}/apply`}>Go to the member site and apply</a></p>
  `,
};

export const notFound: Page = {
  title: 'Page not found',
  nav: '',
  description: 'There is no page at this address.',
  body: () => html`
    <h1>There is no page at this address</h1>
    <p><a href="/">Go to the home page</a></p>
  `,
};
