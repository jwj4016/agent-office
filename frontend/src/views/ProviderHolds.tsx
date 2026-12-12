import {useEffect} from 'react';
import {api} from '../api';
import {useLoad} from '../live';
import {Banner, shortTime} from '../ui';

// ProviderHoldBanner says which AI connections wait for a usage limit, and
// that the work continues by itself. It rechecks so it goes away at the reset.
export function ProviderHoldBanner() {
    const holds = useLoad(() => api.providerHolds(), [], '*');
    const {reload} = holds;
    useEffect(() => {
        const t = setInterval(reload, 60_000);
        return () => clearInterval(t);
    }, [reload]);
    if (!holds.data?.length) return null;
    return (
        <div className="stack tight" style={{padding: 'var(--s-3) var(--s-4) 0'}} role="status">
            {holds.data.map((h) => (
                <Banner key={h.connectionId} tone="warn" title={`${h.name || 'AI'} 사용 한도에 닿았습니다`}>
                    {shortTime(h.until)}까지 이 연결로 새 작업을 시작하지 않습니다. 멈춘 작업은 한도가 풀리면 자동으로 이어집니다.
                </Banner>
            ))}
        </div>
    );
}
