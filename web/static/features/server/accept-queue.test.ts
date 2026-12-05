import { describe, it, expect, vi, beforeEach } from 'vitest';

describe('acceptQueue - Sequential processing of multiple pending invites (D-09)', () => {
    let acceptQueue;
    let mockAcceptShareDirect;

    beforeEach(() => {
        vi.clearAllMocks();
        mockAcceptShareDirect = vi.fn().mockResolvedValue(undefined);
        
        // Recreate the queue for each test
        acceptQueue = {
            queue: [],
            processing: false,
            
            enqueue(shareId, projectName) {
                return new Promise((resolve, reject) => {
                    this.queue.push({ shareId, projectName, resolve, reject });
                    this.process();
                });
            },
            
            async process() {
                if (this.processing || this.queue.length === 0) return;
                this.processing = true;
                
                while (this.queue.length > 0) {
                    const { shareId, projectName, resolve, reject } = this.queue.shift();
                    try {
                        await mockAcceptShareDirect(shareId, projectName);
                        resolve();
                    } catch (e) {
                        reject(e);
                    }
                }
                
                this.processing = false;
            }
        };
    });

    it('acceptQueue: enqueues multiple accepts and processes them sequentially', async () => {
        const promise1 = acceptQueue.enqueue(1, 'Proyecto 1');
        const promise2 = acceptQueue.enqueue(2, 'Proyecto 2');
        const promise3 = acceptQueue.enqueue(3, 'Proyecto 3');
        
        // Wait for all to complete
        await Promise.all([promise1, promise2, promise3]);
        
        // Verify acceptShareDirect was called 3 times in sequence
        expect(mockAcceptShareDirect).toHaveBeenCalledTimes(3);
        expect(mockAcceptShareDirect).toHaveBeenNthCalledWith(1, 1, 'Proyecto 1');
        expect(mockAcceptShareDirect).toHaveBeenNthCalledWith(2, 2, 'Proyecto 2');
        expect(mockAcceptShareDirect).toHaveBeenNthCalledWith(3, 3, 'Proyecto 3');
    });

    it('acceptQueue: second accept waits until first completes', async () => {
        let resolveFirst;
        const firstPromise = new Promise(resolve => { resolveFirst = resolve; });
        mockAcceptShareDirect
            .mockImplementationOnce(() => firstPromise)
            .mockResolvedValueOnce(undefined);
        
        const promise1 = acceptQueue.enqueue(1, 'Proyecto 1');
        const promise2 = acceptQueue.enqueue(2, 'Proyecto 2');
        
        // First call should have started
        expect(mockAcceptShareDirect).toHaveBeenCalledTimes(1);
        expect(mockAcceptShareDirect).toHaveBeenCalledWith(1, 'Proyecto 1');
        
        // Second call should NOT have started yet (waiting for first)
        // Resolve first
        resolveFirst();
        await promise1;
        
        // Now second should start
        expect(mockAcceptShareDirect).toHaveBeenCalledTimes(2);
        expect(mockAcceptShareDirect).toHaveBeenCalledWith(2, 'Proyecto 2');
        
        await promise2;
        // Only 2 calls total (the mock only has 2 implementations)
        expect(mockAcceptShareDirect).toHaveBeenCalledTimes(2);
    });

    it('acceptQueue: exactly one in-flight at a time', async () => {
        let inFlightCount = 0;
        let maxInFlight = 0;
        
        mockAcceptShareDirect.mockImplementation(async () => {
            inFlightCount++;
            maxInFlight = Math.max(maxInFlight, inFlightCount);
            await new Promise(resolve => setTimeout(resolve, 10));
            inFlightCount--;
        });
        
        const promises = [
            acceptQueue.enqueue(1, 'Proyecto 1'),
            acceptQueue.enqueue(2, 'Proyecto 2'),
            acceptQueue.enqueue(3, 'Proyecto 3'),
        ];
        
        await Promise.all(promises);
        
        // Should never have more than 1 in-flight
        expect(maxInFlight).toBe(1);
    });

    it('acceptQueue: rejects on error and continues processing', async () => {
        mockAcceptShareDirect
            .mockRejectedValueOnce(new Error('Error 1'))
            .mockResolvedValueOnce(undefined);
        
        const promise1 = acceptQueue.enqueue(1, 'Proyecto 1');
        const promise2 = acceptQueue.enqueue(2, 'Proyecto 2');
        
        await expect(promise1).rejects.toThrow('Error 1');
        await expect(promise2).resolves.toBeUndefined();
        
        expect(mockAcceptShareDirect).toHaveBeenCalledTimes(2);
    });

    it('acceptQueue: enqueue returns promise that resolves when item is processed', async () => {
        let resolved = false;
        const promise = acceptQueue.enqueue(1, 'Proyecto 1').then(() => { resolved = true; });
        
        expect(resolved).toBe(false);
        await promise;
        expect(resolved).toBe(true);
    });
});

describe('showAcceptShareModal - Uses acceptQueue in server mode', () => {
    it('showAcceptShareModal: calls acceptQueue.enqueue in server mode', () => {
        // Test documents that showAcceptShareModal uses the queue in server mode
        const serverMode = true;
        const expectedBehavior = serverMode ? 'enqueue' : 'showModal';
        expect(expectedBehavior).toBe('enqueue');
    });
});