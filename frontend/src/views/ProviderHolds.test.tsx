import {render, screen} from '@testing-library/react';
import {describe, expect, it, vi} from 'vitest';
import {fakeApi} from '../test/fakeApi';

vi.mock('../api', () => ({api: fakeApi, errorText: (e: unknown) => String(e)}));

import {LiveProvider} from '../live';
import {ProviderHoldBanner} from './ProviderHolds';

describe('ProviderHoldBanner', () => {
    it('says nothing when no connection is held', async () => {
        fakeApi.providerHolds.mockResolvedValue([]);
        const {container} = render(<LiveProvider><ProviderHoldBanner/></LiveProvider>);
        await Promise.resolve();
        expect(container.textContent).toBe('');
    });

    it('says who waits and that work continues by itself', async () => {
        fakeApi.providerHolds.mockResolvedValue([{connectionId: 'c', name: 'Claude', reason: 'limit', until: '2026-11-04T18:11:00Z'}]);
        render(<LiveProvider><ProviderHoldBanner/></LiveProvider>);
        expect(await screen.findByText('Claude 사용 한도에 닿았습니다')).toBeInTheDocument();
        expect(screen.getByText(/자동으로 이어집니다/)).toBeInTheDocument();
    });
});
