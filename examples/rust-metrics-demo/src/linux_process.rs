use std::{fs, time::Instant};

pub struct ProcessMetrics {
    ticks_per_second: Option<f64>,
    previous: Option<(Instant, u64)>,
}

impl ProcessMetrics {
    pub fn new() -> Self {
        Self {
            ticks_per_second: clock_ticks_per_second().map(|ticks| ticks as f64),
            previous: None,
        }
    }

    pub fn sample(&mut self) -> (Option<f64>, Option<u64>) {
        (self.cpu_cores(), resident_bytes())
    }

    fn cpu_cores(&mut self) -> Option<f64> {
        let frequency = self.ticks_per_second?;
        let ticks = cpu_ticks()?;
        let now = Instant::now();
        let (previous_time, previous_ticks) = self.previous.replace((now, ticks))?;
        let elapsed = now.duration_since(previous_time).as_secs_f64();
        if elapsed == 0.0 {
            return None;
        }
        Some(ticks.checked_sub(previous_ticks)? as f64 / frequency / elapsed)
    }
}

fn clock_ticks_per_second() -> Option<usize> {
    // Linux exposes USER_HZ as AT_CLKTCK in the native-word auxiliary vector.
    const AT_CLKTCK: usize = 17;
    const WORD: usize = size_of::<usize>();
    let auxv = fs::read("/proc/self/auxv").ok()?;
    for entry in auxv.chunks_exact(2 * WORD) {
        let key = usize::from_ne_bytes(entry[..WORD].try_into().ok()?);
        let value = usize::from_ne_bytes(entry[WORD..].try_into().ok()?);
        if key == AT_CLKTCK {
            return (value > 0).then_some(value);
        }
        if key == 0 {
            break;
        }
    }
    None
}

fn cpu_ticks() -> Option<u64> {
    let stat = fs::read_to_string("/proc/self/stat").ok()?;
    // The process name in parentheses can contain spaces and closing parentheses.
    let (_, fields) = stat.rsplit_once(')')?;
    let mut fields = fields.split_whitespace().skip(11);
    let user: u64 = fields.next()?.parse().ok()?;
    let system: u64 = fields.next()?.parse().ok()?;
    user.checked_add(system)
}

fn resident_bytes() -> Option<u64> {
    let status = fs::read_to_string("/proc/self/status").ok()?;
    let value = status.lines().find_map(|line| line.strip_prefix("VmRSS:"))?;
    let kib: u64 = value.trim().strip_suffix(" kB")?.trim().parse().ok()?;
    kib.checked_mul(1024)
}
