# Physics knowledge-map gap analysis

Date: 2026-12-29
Scope: five physics and mathematical-physics domains: `classical_mechanics`, `electromagnetism`, `thermodynamics_statmech`, `quantum_mechanics` and `mathematical_physics`.

## Method

The analysis compares the 250 concept labels, their subdomains, prerequisite edges and course wiring against the usual topic groups of an undergraduate physics sequence:

- calculus-based mechanics;
- electricity and magnetism;
- thermal and statistical physics;
- waves and optics;
- quantum mechanics;
- special and general relativity;
- mathematical physics.

It checks the knowledge map at label level. The content audit in `docs/audit/physics-foundations-audit.md` shows that the delivered lessons and practice do not yet implement these labels. A label-only map therefore overstates readiness.

## Coverage by domain

| Domain | Concepts | Subdomains | Canonical coverage at label level | Main gaps |
|---|---:|---|---|---|
| `classical_mechanics` | 50 | 5 × 10: kinematics, Newtonian dynamics, conservation, rotation and gravity, oscillations and analytical mechanics | Kinematics, Newton's laws, friction and drag, work-energy, momentum, collisions, rigid bodies, non-inertial frames, gravitation, oscillators, Lagrangian and Hamiltonian mechanics, introductory special relativity | Special relativity has only 2 concepts (`mech.osc.lorentz_kinematics`, `mech.osc.four_momentum`) and no dedicated track. Continuum mechanics sits separately in `continuum_fluid_mechanics`. The remaining core mechanics labels are broad. |
| `electromagnetism` | 50 | 5 × 10: electrostatics, dielectrics and circuits, magnetostatics, electrodynamics, waves and relativity | Coulomb and Gauss, potentials, conductors, images and multipoles, capacitors and dielectrics, DC and AC circuits, magnetostatics and magnetic media, induction, Maxwell equations, Poynting theorem, waves, radiation and field tensor | Electric and magnetic multipole radiation beyond the electric dipole is limited. Antennas, nonlinear optics, plasma physics and numerical field methods are absent. Core undergraduate electromagnetism is represented at label level. |
| `thermodynamics_statmech` | 50 | 5 × 10: laws, entropy and engines, potentials, kinetic theory and ensembles, quantum statistics | Laws of thermodynamics, processes, cycles, entropy and exergy, thermodynamic potentials and phase equilibrium, kinetic theory, ensembles and partition functions, Fermi and Bose statistics, blackbody radiation, Debye solids and mean-field Ising | Transport coefficients beyond mean free path, Onsager reciprocity, non-equilibrium thermodynamics, critical exponents beyond mean field and advanced phase-transition theory are missing from this domain. Rigorous statistical mechanics is partly in `mathematical_physics`. |
| `quantum_mechanics` | 50 | 5 × 10: waves and optics, foundations, one-dimensional systems, three-dimensional formalism, spin and approximation methods | Wave dynamics, geometric optics, interference and diffraction, photoelectric and Compton effects, de Broglie waves, Schrodinger equations, one-dimensional potentials, harmonic oscillator, scattering matrix, bra-ket formalism, angular momentum, hydrogen, spin, perturbation theory, WKB, Fermi golden rule, entanglement | Waves and optics is only 10 concepts inside the quantum domain. There is no standalone optics course, no Fourier optics, optical instruments or aberrations, photonics or lasers, no three-dimensional partial-wave scattering, no open quantum systems and no second quantization or quantum field theory. Relativistic Dirac theory is only in `mathematical_physics`. |
| `mathematical_physics` | 50 | 5 × 10: symplectic geometry, quantum spectral theory, symmetry and representations, rigorous statistical mechanics, Lorentzian relativity and gauge theory | Symplectic and Hamiltonian geometry, spectral theory, operator domains and scattering, representation theory, Dirac and Clifford theory, rigorous Gibbs and Ising theory, renormalization, Lorentzian geometry, Einstein equations and gauge bundles | Broad for a capstone at label level. Axiomatic quantum field theory and advanced integrable-systems breadth are absent. The domain is not a substitute for a standalone relativity or optics sequence. |
| Relativity (cross-domain) | distributed | Embedded in three domains | Special-relativistic kinematics and four-momentum in mechanics, field tensor and covariant Maxwell in electromagnetism, Lorentzian geometry and Einstein equations in mathematical physics | No dedicated `relativity` domain or course. Missing a coherent progression through spacetime geometry, equivalence principle, experimental tests, cosmology and gravitational radiation. |
| Waves and optics (cross-domain) | 10 in `qm.waves_optics` plus related electromagnetism concepts | Embedded in quantum mechanics and electromagnetism | Wave equation, standing waves, superposition, Doppler, dispersion, geometric optics, double slit, thin films, Fraunhofer diffraction and Rayleigh resolution | No dedicated waves-and-optics domain or course. Polarization, optical instruments, Fourier optics, lasers and photonics are thin or absent. |

## Knowledge-map conclusion

1. **The headline map is broad.** The five physics domains have coherent subdomain labels and dense prerequisite connectivity. No prerequisite edge is dangling and every concept is reachable from a course target.
2. **The map is not yet a quality map.** All 250 concepts have templated lessons and generic combinatorial or algebraic generators. Label coverage cannot compensate for absent physics instruction.
3. **The clearest structural gaps are domain and course gaps, not extra concept count.** Waves and optics exists only as a 10-concept subdomain of quantum mechanics. Relativity is fragmented across mechanics, electromagnetism and the mathematical-physics capstone with no dedicated domain or course.
4. **A blanket 50-to-120 expansion is not justified.** Adding 70 concepts to each domain now would produce more template or padded items. It would increase the review burden without proving that any learner gains a missing prerequisite, model or canonical topic.

## Recommended sequence

1. **P0: Repair the existing 250 concepts.** Replace the lessons, KP shards and generator families with physics content. Do not mark the five domains complete while the template finding stands.
2. **P0: Human review the replacements.** Use Rubric A, Rubric B and the physics checklist in `docs/audit/physics-foundations-audit.md`. Require two independent reviewers for physics concepts.
3. **P1: Map standalone waves/optics and relativity.** Decide whether each becomes its own domain and course or an explicit cross-domain track with a complete prerequisite sequence. A 10-concept embedded subdomain is not equivalent to a full course.
4. **P1: Record canonical topic coverage per domain.** Mark each canonical topic as covered, planned or out of scope before authoring additions.
5. **P2: Expand only against identified gaps.** Add targeted concepts where the canonical map or learner evidence demonstrates a missing prerequisite, model or application.
6. **P3: Revisit the 120-concept floor domain by domain.** Authorize the follow-up only after a domain has a clean human-reviewed defect record and a specific knowledge-map need.

The next step is remediation and human review of the existing physics foundations, not larger waves.
