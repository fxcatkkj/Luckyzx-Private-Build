//! CPU staging for texture reads. Keep small reads local. Larger reads can
//! borrow one process-wide spare; checked-out buffers belong to the caller.
use std::cell::RefCell;
use std::sync::Mutex;

pub(crate) struct ReadScratch {
    spare: Mutex<Vec<u8>>,
}

impl ReadScratch {
    pub(crate) const fn new() -> Self {
        Self { spare: Mutex::new(Vec::new()) }
    }

    pub(crate) fn with<R>(&self, local: &RefCell<Vec<u8>>, size: usize, small_host: bool, read: impl FnOnce(&mut [u8]) -> R) -> R {
        let (local_limit, shared_limit) = if small_host { (4 << 20, 32 << 20) } else { (16 << 20, 128 << 20) };
        if size <= local_limit && let Ok(mut buf) = local.try_borrow_mut() {
            if buf.len() < size {
                // Round up within the budget so gradual growth needn't reallocate on every read.
                let target = size.next_power_of_two();
                let extra = target - buf.len();
                buf.reserve_exact(extra);
                buf.resize(target, 0);
            }
            return read(&mut buf[..size]);
        }
        if size > shared_limit {
            return read(&mut vec![0; size]);
        }
        let mut buf = std::mem::take(&mut *self.spare.lock().unwrap_or_else(|e| e.into_inner()));
        if buf.len() < size {
            buf.reserve_exact(size - buf.len());
            buf.resize(size, 0);
        }
        let result = read(&mut buf[..size]);
        let mut spare = self.spare.lock().unwrap_or_else(|e| e.into_inner());
        if buf.capacity() <= shared_limit && buf.capacity() > spare.capacity() {
            std::mem::swap(&mut *spare, &mut buf);
        }
        drop(spare);
        result
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn eight_live_workers_share_one_idle_buffer() {
        use std::sync::Barrier;
        let pool = ReadScratch::new();
        let together = Barrier::new(8);
        std::thread::scope(|scope| {
            for value in 1..=8u8 {
                let (pool, together) = (&pool, &together);
                scope.spawn(move || {
                    let local = RefCell::default();
                    pool.with(&local, 16 << 20, true, |bytes| {
                        bytes.fill(value);
                        together.wait();
                        assert!(bytes.iter().all(|b| *b == value));
                    });
                    assert_eq!(local.borrow().capacity(), 0);
                    together.wait();
                    assert_eq!(pool.spare.lock().unwrap().capacity(), 16 << 20);
                });
            }
        });
    }

    #[test]
    fn repeated_and_oversized_reads_preserve_the_idle_budget() {
        let pool = ReadScratch::new();
        let local = RefCell::default();
        pool.with(&local, 0, true, |bytes| assert!(bytes.is_empty()));
        pool.with(&local, 3 << 20, true, |bytes| assert_eq!(bytes.len(), 3 << 20));
        let ptr = pool.with(&local, 8 << 20, true, |bytes| bytes.as_ptr());
        pool.with(&local, 6 << 20, true, |bytes| assert_eq!(ptr, bytes.as_ptr()));
        pool.with(&local, (32 << 20) + 1, true, |bytes| *bytes.last_mut().unwrap() = 42);
        assert_eq!(local.borrow().capacity(), 4 << 20);
        assert_eq!(pool.spare.lock().unwrap().capacity(), 8 << 20);
    }
}
