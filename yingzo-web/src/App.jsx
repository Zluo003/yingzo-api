import { formatNumber, message, getIntlLocale, t as tr } from "./i18n/index.js";
import { LanguageSwitcher } from './i18n/LocaleProvider.jsx';
import { useTranslation } from 'react-i18next';
import { Trans } from "react-i18next";
import { useEffect, useRef, useState } from 'react';
import LandingPage from './LandingPage.jsx';
import ModelPlaza from './ModelPlaza.jsx';
import DownloadPage from './DownloadPage.jsx';
import TutorialsPage from './TutorialsPage.jsx';
import UsageDashboard from './UsageDashboard.jsx';
import ApiKeysPage from './ApiKeysPage.jsx';
import { resolveUserBalanceSummary } from './api-keys.js';
import Auth from './Auth.jsx';
import Affiliate from './Affiliate.jsx';
import { request, clearAuthKeys } from './lib.js';
import { hasAuthTokens, pageFromPath, requiresLogin } from './auth-session.js';
import { useAuthSession } from './useAuthSession.jsx';
import { useSiteFavicon } from './useSiteFavicon.jsx';
import { useTutorialConfig } from './useTutorialConfig.jsx';
import { Recharge, PaymentResult, StripePayment, AirwallexPayment } from './recharge.jsx';
import { AnnouncementBell, AnnouncementPopup, fetchAnnouncements, resetAnnouncements } from './announcements.jsx';
function getNav() {
  return [['home', tr("首页")], ['download', tr("软件下载")], ['tutorials', tr("使用教程")], ['keys', tr("API Key 管理")], ['models', tr("模型广场")], ['usage', tr("使用记录")], ['recharge', tr("充值")], ['affiliate', tr("邀请返利")]];
}
function Logo() {
  return <img className="logo" src="/assets/yingzo-logo.png" alt="Yingzo" />;
}
function Toast({
  message,
  onClose
}) {
  return message ? <div className="toast" onClick={onClose}>{tr(message)}</div> : null;
}
function Shell({
  page,
  setPage,
  children,
  user,
  onLogout,
  tutorialsEnabled
}) {
  const visibleNav = getNav().filter(([id]) => id !== 'tutorials' || tutorialsEnabled);
  return <div className="app-shell"><aside><Logo /><LanguageSwitcher className="sidebar-language" /><div className="eyebrow">YINGZO / CREATIVE AGENT</div><nav>{visibleNav.map(([id, label]) => <button key={id} className={page === id ? 'active' : ''} onClick={() => {
          history.pushState({}, '', id === 'home' ? '/' : `/${id}`);
          setPage(id);
        }}>{label}</button>)}</nav>{user && <div className="bell-row"><AnnouncementBell /></div>}<div className="aside-note"><Trans i18nKey="让想法自然生长<0/><1>Stories · Images · Video</1>" components={[<br />, <small />]} /></div><button className="user-chip" onClick={() => setPage('profile')}><span>{user?.avatar_url ? <img src={user.avatar_url} alt="" /> : (user?.username || user?.name || user?.email || 'Y').slice(0, 1)}</span>{user?.username || user?.name || tr("创作者")}</button></aside><div className="shell-mobile-nav"><Logo /><LanguageSwitcher /><select aria-label={tr("工作区导航")} value={page} onChange={event => {
        const id = event.target.value;
        history.pushState({}, '', id === 'home' ? '/' : `/${id}`);
        setPage(id);
      }}>{[...visibleNav, ['profile', tr("个人资料")]].map(([id, label]) => <option key={id} value={id}>{label}</option>)}</select></div><main>{children}</main></div>;
}
function Page({
  title,
  desc,
  children
}) {
  return <><div className="page-head"><div><p className="kicker">YINGZO / WORKSPACE</p><h1>{title}</h1><p className="muted">{desc}</p></div></div>{children}</>;
}
function Usage() {
  return <Page title={tr("使用记录")} desc={tr("查看创作请求、媒体生成与余额消耗，金额单位为人民币。")}><UsageDashboard /></Page>;
}
function Profile({
  setUser,
  onLogout
}) {
  const [p, setP] = useState(null),
    [name, setName] = useState(''),
    [avatar, setAvatar] = useState(''),
    [pw, setPw] = useState({
      old: '',
      next: '',
      confirm: ''
    }),
    [msg, setMsg] = useState(''),
    [err, setErr] = useState('');
  useEffect(() => {
    request('/user/profile').then(x => {
      setP(x);
      setName(x.username || '');
      setAvatar(x.avatar_url || '');
    }).catch(e => setErr(e.message));
  }, []);
  function chooseAvatar(e) {
    const f = e.target.files?.[0];
    if (!f) return;
    if (!f.type.startsWith('image/')) return setErr(message("请选择图片文件"));
    const r = new FileReader();
    r.onload = () => setAvatar(String(r.result || ''));
    r.readAsDataURL(f);
  }
  async function save() {
    try {
      const x = await request('/user', {
        method: 'PUT',
        body: JSON.stringify({
          username: name,
          avatar_url: avatar || null
        })
      });
      setP(x);
      setUser?.(x);
      localStorage.setItem('auth_user', JSON.stringify(x));
      setMsg(message("资料已保存"));
    } catch (e) {
      setErr(e.message);
    }
  }
  async function change() {
    if (pw.next.length < 6 || pw.next !== pw.confirm) return setErr(message("新密码至少 6 位且两次输入必须一致"));
    try {
      await request('/user/password', {
        method: 'PUT',
        body: JSON.stringify({
          old_password: pw.old,
          new_password: pw.next
        })
      });
      setPw({
        old: '',
        next: '',
        confirm: ''
      });
      setMsg(message("密码已更新"));
    } catch (e) {
      setErr(e.message);
    }
  }
  const profileBalance = resolveUserBalanceSummary(p);
  return <Page title={tr("个人资料")} desc={tr("管理你的身份、偏好与安全设置。")}><div className="profile-actions-row"><button className="profile-logout" onClick={onLogout}>{tr("退出登录")}</button></div>{err && <div className="error">{tr(err)}</div>}<Toast message={tr(msg)} onClose={() => setMsg('')} /><div className="profile-summary panel"><label className="avatar avatar-edit" title={tr("点击更换头像")}><input type="file" accept="image/*" onChange={chooseAvatar} />{avatar ? <img src={avatar} alt={tr("头像")} /> : (p?.username || p?.email || 'U').slice(0, 1).toUpperCase()}<span>{tr("编辑")}</span></label><div><h2>{p?.username || p?.email || '—'}</h2><p className="muted">{p?.email}</p><span className="badge">{p?.role === 'admin' ? tr("管理员") : tr("创作者")}</span> <span className="badge">{p?.status === 'active' ? tr('Active') : p?.status ? tr('Inactive') : tr('启用')}</span></div><div className="profile-stats"><div><small>{profileBalance.allocatedQuota > 0 ? tr("公共余额池") : tr("账户余额")}</small><strong>¥{formatNumber(profileBalance.availableBalance, {
              minimumFractionDigits: 2,
              maximumFractionDigits: 2
            })}</strong>{profileBalance.allocatedQuota > 0 && <span className="balance-subnote">{tr("账户总额 ¥{{value1}}（含 Key 已分配剩余 ¥{{value2}}）", {
              value1: formatNumber(profileBalance.totalBalance, {
                minimumFractionDigits: 2,
                maximumFractionDigits: 2
              }),
              value2: formatNumber(profileBalance.allocatedQuota, {
                minimumFractionDigits: 2,
                maximumFractionDigits: 2
              })
            })}</span>}</div><div><small>{tr("并发限制")}</small><strong>{p?.concurrency ?? '—'}</strong></div><div><small>{tr("注册时间")}</small><strong>{p?.created_at ? new Date(p.created_at).toLocaleDateString(getIntlLocale()) : '—'}</strong></div></div></div><div className="form-grid"><div className="panel form-card"><h2>{tr("资料与头像")}</h2><p className="muted">{tr("点击上方头像即可上传新头像。")}</p><label>{tr("昵称")}<input value={name} onChange={e => setName(e.target.value)} placeholder={tr("你的昵称")} /></label><button className="dark" onClick={save}>{tr("保存资料 →")}</button></div><div className="panel form-card"><h2>{tr("更改密码")}</h2><label>{tr("当前密码")}<input type="password" value={pw.old} onChange={e => setPw({
            ...pw,
            old: e.target.value
          })} /></label><label>{tr("新密码")}<input type="password" value={pw.next} onChange={e => setPw({
            ...pw,
            next: e.target.value
          })} /></label><label>{tr("确认新密码")}<input type="password" value={pw.confirm} onChange={e => setPw({
            ...pw,
            confirm: e.target.value
          })} /></label><button className="dark" onClick={change}>{tr("更新密码 →")}</button></div></div></Page>;
}
export function App() {
  useSiteFavicon();
  const {
    i18n: language
  } = useTranslation();
  const [page, setPage] = useState(() => pageFromPath(location.pathname));
  const {
    user,
    status,
    setUser,
    retry
  } = useAuthSession();
  const {
    config: tutorialConfig,
    loading: tutorialsLoading
  } = useTutorialConfig(page);
  const tutorialsEnabled = tutorialConfig?.enabled === true;
  const authenticated = status === 'authenticated' && hasAuthTokens();
  const protectedPage = requiresLogin(page);
  const firstAuthRef = useRef(true);
  useEffect(() => {
    const title = {
      keys: 'API Key 管理',
      usage: '使用记录',
      profile: '个人资料',
      recharge: '充值',
      affiliate: '邀请返利',
      login: '登录',
      register: '创建账户',
      'forgot-password': '找回你的密码。',
      'reset-password': '重设密码'
    }[page];
    if (title) document.title = `${tr(title)} · Yingzo`;
  }, [page, language.language]);
  useEffect(() => {
    if (page === 'tutorials' && !tutorialsLoading && !tutorialsEnabled) {
      history.replaceState({}, '', '/');
      setPage('home');
    }
  }, [page, tutorialsLoading, tutorialsEnabled]);
  function logout() {
    clearAuthKeys();
    setUser(null);
    history.pushState({}, '', '/');
    setPage('home');
  }
  useEffect(() => {
    const onPop = () => setPage(pageFromPath(location.pathname));
    addEventListener('popstate', onPop);
    return () => removeEventListener('popstate', onPop);
  }, []);
  useEffect(() => {
    if (protectedPage && (status === 'anonymous' || status === 'authenticated' && !hasAuthTokens())) {
      history.replaceState({}, '', '/login');
      setPage('login');
    }
  }, [page, protectedPage, status]);

  // Announcements only run after the server has confirmed the session.
  useEffect(() => {
    if (authenticated) {
      if (firstAuthRef.current) {
        firstAuthRef.current = false;
        fetchAnnouncements(false);
      } else {
        const timer = setTimeout(() => fetchAnnouncements(true), 3000);
        return () => clearTimeout(timer);
      }
    } else {
      firstAuthRef.current = false;
      resetAnnouncements();
    }
  }, [authenticated]);
  useEffect(() => {
    if (authenticated) fetchAnnouncements(false);
  }, [page, authenticated]);
  useEffect(() => {
    const onVisible = () => {
      if (authenticated && document.visibilityState === 'visible') fetchAnnouncements(false);
    };
    document.addEventListener('visibilitychange', onVisible);
    return () => document.removeEventListener('visibilitychange', onVisible);
  }, [authenticated]);
  if (protectedPage && !authenticated) {
    if (status === 'error') return <div className="auth-page"><div className="result-card" role="alert"><h1>{tr("暂时无法确认登录状态")}</h1><p>{tr("请检查网络连接后重试。")}</p><button className="dark" onClick={retry}>{tr("重试")}</button></div></div>;
    if (status === 'checking') return <div className="auth-page" role="status">{tr("正在确认登录状态…")}</div>;
    return null;
  }
  if (page === 'payment/stripe') return <><LanguageSwitcher className="payment-language" /><StripePayment /><AnnouncementPopup /></>;
  if (page === 'payment/airwallex') return <><LanguageSwitcher className="payment-language" /><AirwallexPayment /><AnnouncementPopup /></>;
  if (page === 'payment/result' || page === 'recharge/result') return <><LanguageSwitcher className="payment-language" /><PaymentResult setUser={setUser} /><AnnouncementPopup /></>;
  if (['login', 'register', 'forgot-password', 'reset-password'].includes(page)) return <><Auth key={page} mode={page} setPage={setPage} setUser={setUser} /><AnnouncementPopup /></>;
  if (page === 'download') return <><DownloadPage setPage={setPage} user={user} /><AnnouncementPopup /></>;
  if (page === 'tutorials') {
    if (tutorialsLoading) return <div className="tutorial-empty" role="status">{tr("正在加载…")}</div>;
    if (!tutorialsEnabled) return null;
    return <><TutorialsPage config={tutorialConfig} setPage={setPage} user={authenticated ? user : null} /><AnnouncementPopup /></>;
  }
  if (page === 'home') return <><LandingPage setPage={setPage} user={user} tutorialsEnabled={tutorialsEnabled} /><AnnouncementPopup /></>;
  return <><Shell page={page} setPage={setPage} user={user} onLogout={logout} tutorialsEnabled={tutorialsEnabled}>
    {page === 'affiliate' ? <Affiliate setUser={setUser} /> : page === 'keys' ? <ApiKeysPage user={user} setUser={setUser} /> : page === 'models' ? <ModelPlaza /> : page === 'usage' ? <Usage /> : page === 'profile' ? <Profile setUser={setUser} onLogout={logout} /> : <Recharge user={user} setUser={setUser} />}
  </Shell><AnnouncementPopup /></>;
}
